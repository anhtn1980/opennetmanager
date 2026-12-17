// Package store is the PostgreSQL repository of the vault (migrations 0005 and 0009).
// It moves key material and metadata only; it never sees a plaintext.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/vault"
)

// Store implements vault.Repository on the application pool.
type Store struct{ pool *pgxpool.Pool }

// New returns a store.
func New(pool *pgxpool.Pool) *Store { return &Store{pool} }

var _ vault.Repository = (*Store)(nil)

const columns = `id, purpose, provider, algorithm, kek_id, wrapped_dek, nonce, ciphertext, external_ref,
	version, rotated_at, created_at, updated_at`

func scan(row pgx.CollectableRow) (vault.Entry, error) {
	var e vault.Entry
	var purpose string
	err := row.Scan(&e.ID, &purpose, &e.Provider, &e.Algorithm, &e.KEKID, &e.WrappedDEK, &e.Nonce, &e.Ciphertext,
		&e.ExternalRef, &e.Version, &e.RotatedAt, &e.CreatedAt, &e.UpdatedAt)
	e.Purpose = vault.Purpose(purpose)
	return e, err
}

func wrap(err error) error { return fmt.Errorf("vault store: %w", err) }

// Insert adds an entry.
func (s *Store) Insert(ctx context.Context, e vault.Entry) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO onm.vault_entry (id, purpose, provider, algorithm, kek_id, wrapped_dek,
		nonce, ciphertext, external_ref, version) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		e.ID, string(e.Purpose), e.Provider, e.Algorithm, e.KEKID, e.WrappedDEK, e.Nonce, e.Ciphertext, e.ExternalRef, e.Version)
	if err != nil {
		return wrap(err)
	}
	return nil
}

// Get returns an entry, or vault.ErrNotFound.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (vault.Entry, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM onm.vault_entry WHERE id = $1`, id)
	if err != nil {
		return vault.Entry{}, wrap(err)
	}
	e, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return vault.Entry{}, vault.ErrNotFound
	}
	if err != nil {
		return vault.Entry{}, wrap(err)
	}
	return e, nil
}

// HasPurpose reports whether any entry has the purpose.
func (s *Store) HasPurpose(ctx context.Context, purpose vault.Purpose) (bool, error) {
	var found bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM onm.vault_entry WHERE purpose = $1)`, string(purpose)).Scan(&found)
	if err != nil {
		return false, wrap(err)
	}
	return found, nil
}

// List returns up to limit entries with an id greater than after, by id.
func (s *Store) List(ctx context.Context, after uuid.UUID, limit int) ([]vault.Entry, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM onm.vault_entry WHERE id > $1 ORDER BY id LIMIT $2`, after, limit)
	if err != nil {
		return nil, wrap(err)
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, wrap(err)
	}
	return out, nil
}

// Replace stores a rotated secret if the entry still has oldVersion.
func (s *Store) Replace(ctx context.Context, e vault.Entry, oldVersion int32) error {
	tag, err := s.pool.Exec(ctx, `UPDATE onm.vault_entry SET provider = $3, algorithm = $4, kek_id = $5,
			wrapped_dek = $6, nonce = $7, ciphertext = $8, external_ref = $9, version = $10,
			rotated_at = now(), updated_at = now()
		WHERE id = $1 AND version = $2`,
		e.ID, oldVersion, e.Provider, e.Algorithm, e.KEKID, e.WrappedDEK, e.Nonce, e.Ciphertext, e.ExternalRef, e.Version)
	if err != nil {
		return wrap(err)
	}
	return s.changed(ctx, e.ID, tag.RowsAffected())
}

// Rewrap replaces the wrapped DEK if the entry is still wrapped with oldKEK.
func (s *Store) Rewrap(ctx context.Context, id uuid.UUID, oldKEK, newKEK string, wrapped []byte) error {
	tag, err := s.pool.Exec(ctx, `UPDATE onm.vault_entry SET kek_id = $3, wrapped_dek = $4, updated_at = now()
		WHERE id = $1 AND kek_id = $2 AND provider = 'local'`, id, oldKEK, newKEK, wrapped)
	if err != nil {
		return wrap(err)
	}
	return s.changed(ctx, id, tag.RowsAffected())
}

// Delete removes an entry.
func (s *Store) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM onm.vault_entry WHERE id = $1`, id)
	if err != nil {
		return wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return vault.ErrNotFound
	}
	return nil
}

// changed maps "no row updated" to ErrNotFound or ErrConflict.
func (s *Store) changed(ctx context.Context, id uuid.UUID, n int64) error {
	if n == 1 {
		return nil
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM onm.vault_entry WHERE id = $1)`, id).Scan(&exists); err != nil {
		return wrap(err)
	}
	if !exists {
		return vault.ErrNotFound
	}
	return vault.ErrConflict
}
