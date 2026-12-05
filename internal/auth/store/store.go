// Package store keeps users, roles, sessions and API tokens in PostgreSQL
// (SPEC-001 §4.3). It is the only code that reads or writes those tables.
//
// The store never sees a password, a session id or an API token: callers pass an
// Argon2id hash or the Digest of a secret (SEC-002, SEC-004, SEC-006). The
// stored password hash leaves the package only in Credentials, and a token hash
// never leaves it. The package writes no logs, and its errors carry no values.
//
// The rules of authentication belong to the auth services: the store does not
// check passwords, permissions or timeouts other than the stored expiry, and it
// does not audit. Times that decide whether something has expired or is due are
// passed in by the caller, and a zero time is refused there: compared with it,
// nothing would have expired.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Errors of the store.
var (
	// ErrNotFound is returned for a row that does not exist, belongs to a
	// deleted user or, where the method says so, is no longer usable.
	ErrNotFound = errors.New("auth store: not found")
	// ErrUsernameTaken is returned when another active user has the username,
	// ignoring case.
	ErrUsernameTaken = errors.New("auth store: username is already used")
	// ErrEmailTaken is returned when another active user has the address,
	// ignoring case.
	ErrEmailTaken = errors.New("auth store: email address is already used")
	// ErrTokenNameTaken is returned when the user has an unrevoked token of the
	// name.
	ErrTokenNameTaken = errors.New("auth store: token name is already used")
	// ErrPrefixTaken is returned when a token has the prefix of an earlier one;
	// the caller generates another token.
	ErrPrefixTaken = errors.New("auth store: token prefix is already used")
	// ErrDigestTaken is returned for a session id or token that is already
	// stored.
	ErrDigestTaken = errors.New("auth store: secret is already stored")
	// ErrUnknownRole is returned for an assignment of a role that does not
	// exist.
	ErrUnknownRole = errors.New("auth store: unknown role")
	// ErrUnknownSite is returned for an assignment to a site that does not exist
	// or is deleted.
	ErrUnknownSite = errors.New("auth store: unknown site")
)

// ValidationError reports a value that may not be stored. It never repeats the
// value.
type ValidationError struct{ Field, Reason string }

func (e *ValidationError) Error() string { return "auth store: " + e.Field + ": " + e.Reason }

// checkNow refuses a time that was never set.
func checkNow(now time.Time) error {
	if now.IsZero() {
		return &ValidationError{"now", "is missing"}
	}
	return nil
}

// DefaultLimit and MaxLimit bound the page of a list. A limit may exceed
// MaxLimit by one, so that a caller can ask whether another page follows.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

func pageLimit(n int) int {
	if n <= 0 {
		return DefaultLimit
	}
	return min(n, MaxLimit+1)
}

// database is what *pgxpool.Pool and pgx.Tx share.
type database interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Queries are the operations of the store on a pool or inside a transaction. A
// method that writes several rows is atomic either way.
type Queries struct{ db database }

// Store is Queries on a pool.
type Store struct {
	Queries
	pool *pgxpool.Pool
}

// New returns a store on a pool: the application pool, or the maintenance pool
// for DeleteExpiredSessions.
func New(pool *pgxpool.Pool) *Store { return &Store{Queries{pool}, pool} }

// On returns the operations inside a transaction of the caller, so that they
// commit together with its other writes. The transaction should be READ
// COMMITTED.
func On(tx pgx.Tx) *Queries { return &Queries{tx} }

// InTx runs fn in one READ COMMITTED transaction and commits it if fn returns
// nil. tx is for the writes of other modules that belong to the same change.
func (s *Store) InTx(ctx context.Context, fn func(q *Queries, tx pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		return fn(&Queries{tx}, tx)
	})
}

// atomic runs fn in a transaction, or in a savepoint of the current one.
func (q *Queries) atomic(ctx context.Context, fn func(*Queries) error) error {
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return translate(err)
	}
	// A no-op after a commit.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(&Queries{tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return translate(err)
	}
	return nil
}

// exec runs a statement and returns the number of rows it changed.
func (q *Queries) exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := q.db.Exec(ctx, sql, args...)
	if err != nil {
		return 0, translate(err)
	}
	return tag.RowsAffected(), nil
}

// execOne is exec for a statement that must change a row.
func (q *Queries) execOne(ctx context.Context, sql string, args ...any) error {
	n, err := q.exec(ctx, sql, args...)
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// one runs a statement that yields at most one row.
func one[T any](ctx context.Context, q *Queries, scan pgx.RowToFunc[T], sql string, args ...any) (T, error) {
	var zero T
	rows, err := q.db.Query(ctx, sql, args...)
	if err != nil {
		return zero, translate(err)
	}
	v, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, ErrNotFound
	}
	if err != nil {
		return zero, translate(err)
	}
	return v, nil
}

func list[T any](ctx context.Context, q *Queries, scan pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	rows, err := q.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, translate(err)
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, translate(err)
	}
	return out, nil
}

// constraintErrors maps what the database refuses to the errors of the store.
var constraintErrors = map[string]error{
	"ux_app_user__username":       ErrUsernameTaken,
	"ux_app_user__email":          ErrEmailTaken,
	"ux_api_token__user_name":     ErrTokenNameTaken,
	"ux_api_token__prefix":        ErrPrefixTaken,
	"ux_api_token__token_hash":    ErrDigestTaken,
	"user_session_pkey":           ErrDigestTaken,
	"fk_user_role__role_key":      ErrUnknownRole,
	"fk_user_role__site_id":       ErrUnknownSite,
	"ck_app_user__status":         &ValidationError{"status", "is not a user status"},
	"ck_app_user__locale":         &ValidationError{"locale", "is not a supported locale"},
	"ux_user_role":                &ValidationError{"roles", "contains an assignment twice"},
	"ck_api_token__prefix":        &ValidationError{"prefix", "must be 8 characters"},
	"ck_user_session__id_hash":    &ValidationError{"id_hash", "is not a SHA-256 digest"},
	"ck_api_token__token_hash":    &ValidationError{"token_hash", "is not a SHA-256 digest"},
	"ck_user_session__user_agent": &ValidationError{"user_agent", "is too long"},
}

// translate turns a database error into an error of the store. A PostgreSQL
// error is not wrapped: its detail can quote whole rows, hashes included.
func translate(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return fmt.Errorf("auth store: %w", err)
	}
	if known, ok := constraintErrors[pg.ConstraintName]; ok {
		return known
	}
	return fmt.Errorf("auth store: database error %s (constraint %q)", pg.Code, pg.ConstraintName)
}
