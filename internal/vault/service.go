package vault

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/audit"
)

// Options configures a Service.
type Options struct {
	Repository Repository
	Audit      AuditSink
	// Key wraps new and rotated secrets.
	Key *Key
	// Previous keys still open entries during a master-key rotation; Rewrap
	// moves those entries to Key.
	Previous []*Key
	// Random defaults to crypto/rand.
	Random io.Reader
}

// Service stores and opens secrets.
type Service struct {
	repo    Repository
	audit   AuditSink
	current *Key
	keys    map[string]*Key
	rand    io.Reader
}

// New returns a service.
func New(o Options) (*Service, error) {
	if o.Repository == nil || o.Audit == nil || o.Key == nil {
		return nil, errors.New("vault: repository, audit sink and key are required")
	}
	if o.Random == nil {
		o.Random = rand.Reader
	}
	keys := map[string]*Key{o.Key.id: o.Key}
	for _, k := range o.Previous {
		if k != nil {
			keys[k.id] = k
		}
	}
	return &Service{repo: o.Repository, audit: o.Audit, current: o.Key, keys: keys, rand: o.Random}, nil
}

// Store encrypts plaintext as a new entry and returns its id. The caller keeps
// and may zero plaintext.
func (s *Service) Store(ctx context.Context, purpose Purpose, plaintext []byte) (uuid.UUID, error) {
	if !purpose.Valid() {
		return uuid.Nil, fmt.Errorf("vault: unknown purpose %q", purpose)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	e := Entry{ID: id, Purpose: purpose, Version: 1}
	if err := seal(s.rand, s.current, &e, plaintext); err != nil {
		return uuid.Nil, err
	}
	if err := s.repo.Insert(ctx, e); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// Open decrypts an entry of the given purpose. It writes the audit record of
// reason first and returns the plaintext only if that succeeded; an entry that
// is missing or has another purpose is recorded as denied. The caller
// zeroes the result with Zero when done (SEC-015).
func (s *Service) Open(ctx context.Context, id uuid.UUID, purpose Purpose, reason Reason) ([]byte, error) {
	if err := reason.check(); err != nil {
		return nil, err
	}
	e, err := s.repo.Get(ctx, id)
	if err == nil && e.Purpose != purpose {
		err = ErrNotFound
	}
	if err != nil {
		// A failed attempt is recorded too, with the purpose that was asked for.
		outcome := "error"
		if errors.Is(err, ErrNotFound) {
			outcome = "denied"
		}
		if auditErr := s.audit.Write(ctx, record(Entry{ID: id, Purpose: purpose}, reason, outcome)); auditErr != nil {
			return nil, errors.Join(err, fmt.Errorf("vault: audit: %w", auditErr))
		}
		return nil, err
	}
	plain, openErr := s.decrypt(e)
	outcome := "success"
	if openErr != nil {
		outcome = "error"
	}
	if err := s.audit.Write(ctx, record(e, reason, outcome)); err != nil {
		Zero(plain)
		return nil, fmt.Errorf("vault: audit: %w", err)
	}
	if openErr != nil {
		return nil, openErr
	}
	return plain, nil
}

func record(e Entry, r Reason, outcome string) audit.Record {
	details, _ := json.Marshal(struct {
		Purpose  Purpose    `json:"purpose"`
		Version  int32      `json:"version,omitempty"`
		JobRunID *uuid.UUID `json:"job_run_id,omitempty"`
	}{e.Purpose, e.Version, r.JobRunID})
	id := e.ID
	return audit.Record{
		ActorType: r.ActorType, ActorID: r.ActorID, Action: r.Action,
		TargetType: "vault_entry", TargetID: &id, Outcome: outcome,
		CorrelationID: r.CorrelationID, Details: details,
	}
}

func (s *Service) decrypt(e Entry) ([]byte, error) {
	if e.Provider != ProviderLocal {
		return nil, ErrExternal
	}
	k, ok := s.keys[e.KEKID]
	if !ok {
		return nil, ErrUnknownKEK
	}
	return open(k, e)
}

// Rotate replaces the secret of an entry: a new DEK, the next version and the
// current key. The old ciphertext no longer opens under the new version.
func (s *Service) Rotate(ctx context.Context, id uuid.UUID, purpose Purpose, plaintext []byte) error {
	e, err := s.repo.Get(ctx, id)
	if err == nil && e.Purpose != purpose {
		err = ErrNotFound
	}
	if err != nil {
		return err
	}
	old := e.Version
	e.Version++
	e.ExternalRef = nil
	if err := seal(s.rand, s.current, &e, plaintext); err != nil {
		return err
	}
	return s.repo.Replace(ctx, e, old)
}

// Delete removes an entry.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error { return s.repo.Delete(ctx, id) }

// RewrapReport counts the entries Rewrap looked at.
type RewrapReport struct {
	Rewrapped, Current, External int
}

// Rewrap re-wraps, with the current key, the DEK of every local entry wrapped
// with a previous key. Ciphertexts and nonces are not touched (SEC-014). An
// entry whose key is not configured stops it with ErrUnknownKEK.
func (s *Service) Rewrap(ctx context.Context) (RewrapReport, error) {
	var rep RewrapReport
	err := s.each(ctx, func(e Entry) error {
		switch {
		case e.Provider != ProviderLocal:
			rep.External++
			return nil
		case e.KEKID == s.current.id:
			rep.Current++
			return nil
		}
		k, ok := s.keys[e.KEKID]
		if !ok {
			return fmt.Errorf("vault entry %s: %w", e.ID, ErrUnknownKEK)
		}
		dek, err := unwrap(k, e)
		if err != nil {
			return fmt.Errorf("vault entry %s: %w", e.ID, err)
		}
		wrapped, err := wrap(s.rand, s.current, e.ID, dek)
		Zero(dek)
		if err != nil {
			return err
		}
		if err := s.repo.Rewrap(ctx, e.ID, e.KEKID, s.current.id, wrapped); err != nil {
			return fmt.Errorf("vault entry %s: %w", e.ID, err)
		}
		rep.Rewrapped++
		return nil
	})
	return rep, err
}

// VerifyReport counts the entries Verify looked at. Canaries counts the
// key-check entries among OK.
type VerifyReport struct {
	Total, OK, Failed, External, Canaries int
}

// canaryText is the known plaintext of the key-check entry.
const canaryText = "onm-vault-key-check-v1"

// StoreCanary writes a key-check entry (OQ-M1-09). Call it once, when the
// vault has none, so that a restore can be checked against stored data.
func (s *Service) StoreCanary(ctx context.Context) (uuid.UUID, error) {
	return s.Store(ctx, PurposeSystemCanary, []byte(canaryText))
}

// Verify decrypts every local entry with the configured keys and counts the
// results, so a restore can prove that the master key matches the data. The
// plaintexts are zeroed at once and leave nothing in the audit trail but one
// record of the check.
func (s *Service) Verify(ctx context.Context, reason Reason) (VerifyReport, error) {
	var rep VerifyReport
	err := s.each(ctx, func(e Entry) error {
		rep.Total++
		if e.Provider != ProviderLocal {
			rep.External++
			return nil
		}
		plain, err := s.decrypt(e)
		if err == nil && e.Purpose == PurposeSystemCanary && !bytes.Equal(plain, []byte(canaryText)) {
			err = errors.New("vault: key-check entry does not hold the known text")
		}
		Zero(plain)
		if err != nil {
			rep.Failed++
			return nil
		}
		rep.OK++
		if e.Purpose == PurposeSystemCanary {
			rep.Canaries++
		}
		return nil
	})
	if err != nil {
		return rep, err
	}
	details, _ := json.Marshal(rep)
	outcome := "success"
	if rep.Failed > 0 {
		outcome = "error"
	}
	return rep, s.audit.Write(ctx, audit.Record{
		ActorType: reason.ActorType, ActorID: reason.ActorID, Action: "vault.verify",
		TargetType: "vault", Outcome: outcome, CorrelationID: reason.CorrelationID, Details: details,
	})
}

func (s *Service) each(ctx context.Context, fn func(Entry) error) error {
	const page = 500
	after := uuid.Nil
	for {
		list, err := s.repo.List(ctx, after, page)
		if err != nil {
			return err
		}
		for _, e := range list {
			if err := fn(e); err != nil {
				return err
			}
		}
		if len(list) < page {
			return nil
		}
		after = list[len(list)-1].ID
	}
}
