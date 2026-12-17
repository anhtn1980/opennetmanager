// Package store keeps the stored responses of the Idempotency-Key header in
// table onm.api_idempotency (SPEC-001 §4.1, SPEC-005 D13).
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Pending is the status of a row whose first request is still in flight.
const Pending = 0

// DB is the part of a pool or a transaction that the store uses.
type DB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Entry is a stored row as the middleware reads it.
type Entry struct {
	RequestHash []byte
	Status      int
	Response    []byte // nil when the response had no body
	// ClaimedAt identifies the claim when Begin claimed the row; Finish and
	// Abandon change the row only while it still holds this claim.
	ClaimedAt time.Time
}

// Store reads and writes onm.api_idempotency.
type Store struct {
	db     DB
	window time.Duration
	lease  time.Duration
}

// Options tune the replay window and the time after which a row that is still
// in flight counts as abandoned. Zero values take the defaults.
type Options struct {
	Window time.Duration // default 24 h (SPEC-005 D13)
	Lease  time.Duration // default 5 min
}

// New returns a store on db.
func New(db DB, opts Options) *Store {
	if opts.Window <= 0 {
		opts.Window = 24 * time.Hour
	}
	if opts.Lease <= 0 {
		opts.Lease = 5 * time.Minute
	}
	return &Store{db: db, window: opts.Window, lease: opts.Lease}
}

// Begin claims (principal, key) for a new request with the given hash. It
// returns claimed true when the caller now owns the row and must run the
// request, and otherwise the row that is already there. An expired row is
// taken over, and so is a row left in flight for longer than the lease (a
// crash), but only by the same request: another request sees a mismatch.
func (s *Store) Begin(ctx context.Context, principal, key string, hash []byte, now time.Time) (Entry, bool, error) {
	// A row can disappear between the two statements when its request had
	// nothing to keep; the claim is then tried again.
	for range 3 {
		entry, claimed, err := s.begin(ctx, principal, key, hash, now)
		if !errors.Is(err, errGone) {
			return entry, claimed, err
		}
	}
	return Entry{}, false, errors.New("idempotency: the key keeps changing")
}

var errGone = errors.New("idempotency: row deleted")

func (s *Store) begin(ctx context.Context, principal, key string, hash []byte, now time.Time) (entry Entry, claimed bool, err error) {
	// The claim time is the row's created_at, which keeps microseconds.
	now = now.UTC().Truncate(time.Microsecond)
	tag, err := s.db.Exec(ctx, `INSERT INTO onm.api_idempotency AS a (principal_key, key, request_hash, status, response, created_at, expires_at)
		VALUES ($1, $2, $3, 0, NULL, $4, $5)
		ON CONFLICT (principal_key, key) DO UPDATE
		SET request_hash = EXCLUDED.request_hash, status = 0, response = NULL,
		    created_at = EXCLUDED.created_at, expires_at = EXCLUDED.expires_at
		WHERE a.expires_at <= EXCLUDED.created_at
		   OR (a.status = 0 AND a.created_at <= $6 AND a.request_hash = EXCLUDED.request_hash)`,
		principal, key, hash, now, now.Add(s.window), now.Add(-s.lease))
	if err != nil {
		return Entry{}, false, fmt.Errorf("idempotency: claim key: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return Entry{ClaimedAt: now}, true, nil
	}
	var status int16
	err = s.db.QueryRow(ctx, `SELECT request_hash, status, response FROM onm.api_idempotency
		WHERE principal_key = $1 AND key = $2`, principal, key).Scan(&entry.RequestHash, &status, &entry.Response)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, false, errGone
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("idempotency: read key: %w", err)
	}
	entry.Status = int(status)
	return entry, false, nil
}

// Finish stores the final status and body of the row claimed at claimedAt.
// body must be a JSON document, or nil for a response without a body.
func (s *Store) Finish(ctx context.Context, principal, key string, claimedAt time.Time, status int, body []byte) error {
	if status < 200 || status > 599 {
		return fmt.Errorf("idempotency: status %d cannot be stored", status)
	}
	var response any
	if body != nil {
		response = string(body)
	}
	tag, err := s.db.Exec(ctx, `UPDATE onm.api_idempotency SET status = $3, response = $4::jsonb
		WHERE principal_key = $1 AND key = $2 AND status = 0 AND created_at = $5`, principal, key, status, response, claimedAt)
	if err != nil {
		return fmt.Errorf("idempotency: store response: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("idempotency: the claimed key is gone")
	}
	return nil
}

// Abandon deletes the row claimed at claimedAt while it is still in flight,
// so that the key can be used again. A row that another request has taken
// over since is left alone.
func (s *Store) Abandon(ctx context.Context, principal, key string, claimedAt time.Time) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM onm.api_idempotency
		WHERE principal_key = $1 AND key = $2 AND status = 0 AND created_at = $3`, principal, key, claimedAt); err != nil {
		return fmt.Errorf("idempotency: release key: %w", err)
	}
	return nil
}

// DeleteExpired deletes the rows whose replay window ended at or before now
// and returns how many it deleted. The maintenance loop calls it on a store
// built on the onm_maint connection (CARD-M1-31, ADR-018).
func (s *Store) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM onm.api_idempotency WHERE expires_at <= $1`, now)
	if err != nil {
		return 0, fmt.Errorf("idempotency: delete expired keys: %w", err)
	}
	return tag.RowsAffected(), nil
}
