// Package vault is the vault module: envelope-encrypted secrets (SPEC-001
// §4.4, SPEC-004 SEC-012…015, ADR-008).
//
// A 256-bit (or longer) master key, held outside the database, gives a
// key-encryption key (KEK) through HKDF-SHA-256. Each secret gets its own
// random data-encryption key (DEK). The secret is sealed with AES-256-GCM
// under the DEK, with the entry id, purpose and version as associated data, so
// a ciphertext moved to another row does not open. The DEK is sealed under the
// KEK, bound to the entry id, and stored next to the ciphertext with the KEK's
// id, so a new master key only re-wraps DEKs (SEC-014). Only the Go standard
// library is used.
//
// Every Open writes an audit record (credential.read or credential.use)
// before the plaintext is returned. internal/vault/store is the PostgreSQL
// repository.
package vault

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/audit"
)

// Purpose says what a secret is for. The set matches the CHECK of migrations
// 0005 and 0009.
type Purpose string

// The purposes of SPEC-001 §4.4.
const (
	PurposeDeviceCredential    Purpose = "device_credential"
	PurposeNotificationSecret  Purpose = "notification_secret"
	PurposeMFATOTP             Purpose = "mfa_totp"
	PurposeConfigUnredactedKey Purpose = "config_unredacted_key"
	PurposePluginSecret        Purpose = "plugin_secret"
	// PurposeSystemCanary is the key-check entry: a known plaintext written at
	// first start, so that vault verify can check the master key even when no
	// other secret is stored yet (OQ-M1-09, ADR-017).
	PurposeSystemCanary Purpose = "system_canary"
)

// Valid reports whether p is one of the purposes.
func (p Purpose) Valid() bool {
	switch p {
	case PurposeDeviceCredential, PurposeNotificationSecret, PurposeMFATOTP, PurposeConfigUnredactedKey, PurposePluginSecret,
		PurposeSystemCanary:
		return true
	}
	return false
}

// Provider and algorithm values stored on entries.
const (
	ProviderLocal    = "local"
	ProviderExternal = "external"
	AlgorithmAESGCM  = "aes-256-gcm"
)

// Audit actions of an Open (SPEC-001 §4.4).
const (
	ActionRead = "credential.read" // an administrator's action
	ActionUse  = "credential.use"  // a job or collector call that needs the secret
)

// Errors.
var (
	// ErrNotFound: no entry with that id and purpose. A wrong purpose gives the
	// same error, so callers learn nothing about other entries.
	ErrNotFound = errors.New("vault entry not found")
	// ErrDecrypt: the entry does not open with the configured keys, because the
	// master key differs or the row was altered or moved.
	ErrDecrypt = errors.New("vault entry cannot be decrypted with the configured master key")
	// ErrUnknownKEK: no configured key matches the entry's kek_id.
	ErrUnknownKEK = errors.New("vault entry is wrapped with a key that is not configured")
	// ErrConflict: the entry changed since it was read.
	ErrConflict = errors.New("vault entry changed concurrently")
	// ErrExternal: provider external is reserved and cannot be opened yet.
	ErrExternal = errors.New("external vault entries are not supported yet")
)

// Entry is a stored vault row. Its fields are key material and metadata; the
// plaintext is never part of it.
type Entry struct {
	ID          uuid.UUID
	Purpose     Purpose
	Provider    string
	Algorithm   string
	KEKID       string
	WrappedDEK  []byte
	Nonce       []byte
	Ciphertext  []byte
	ExternalRef *string
	Version     int32
	RotatedAt   *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Repository stores entries. internal/vault/store implements it.
type Repository interface {
	Insert(ctx context.Context, e Entry) error
	// Get returns ErrNotFound for an unknown id.
	Get(ctx context.Context, id uuid.UUID) (Entry, error)
	// List returns up to limit entries with an id greater than after, by id.
	List(ctx context.Context, after uuid.UUID, limit int) ([]Entry, error)
	// Replace stores a new secret (rotation) if the entry still has oldVersion;
	// otherwise ErrConflict (ErrNotFound when it is gone).
	Replace(ctx context.Context, e Entry, oldVersion int32) error
	// Rewrap replaces the wrapped DEK if the entry is still wrapped with
	// oldKEK, leaving the ciphertext alone; otherwise ErrConflict.
	Rewrap(ctx context.Context, id uuid.UUID, oldKEK, newKEK string, wrapped []byte) error
	// Delete returns ErrNotFound for an unknown id.
	Delete(ctx context.Context, id uuid.UUID) error
}

// AuditSink receives the audit record of every Open. *audit.Writer satisfies it.
type AuditSink interface {
	Write(ctx context.Context, records ...audit.Record) error
}

// Reason says who opens a secret and why; it becomes the audit record.
type Reason struct {
	// Action is ActionRead or ActionUse.
	Action string
	// ActorType is "user", "system" or "collector"; ActorID the user or
	// collector, when there is one.
	ActorType string
	ActorID   *uuid.UUID
	// JobRunID links a credential.use to its run.
	JobRunID *uuid.UUID
	// CorrelationID is the request or job correlation id.
	CorrelationID string
}

func (r Reason) check() error {
	if r.Action != ActionRead && r.Action != ActionUse {
		return fmt.Errorf("vault: unknown access action %q", r.Action)
	}
	if r.ActorType == "" {
		return errors.New("vault: access needs an actor type")
	}
	return nil
}

// Zero overwrites b, best effort: copies made by the runtime or the caller are
// out of reach (SEC-015).
func Zero(b []byte) { clear(b) }
