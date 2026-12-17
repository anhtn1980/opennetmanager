// Package store keeps sites and locations in PostgreSQL. It implements
// inventory.Repository.
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/inventory"
)

// SiteUse reports whether another module still refers to a site. It reads
// through tx, the transaction that is about to delete the site.
type SiteUse func(ctx context.Context, tx pgx.Tx, siteID uuid.UUID) (bool, error)

// Store is the inventory.Repository of one pool.
type Store struct {
	reader
	pool *pgxpool.Pool
	uses []SiteUse
}

var _ inventory.Repository = (*Store)(nil)

// New returns a store on the application pool. Every module with a table that
// refers to site passes a SiteUse, so that a site in use is not deleted; the
// collector module's is required.
func New(pool *pgxpool.Pool, collectors SiteUse, more ...SiteUse) *Store {
	return &Store{reader: reader{pool}, pool: pool, uses: append([]SiteUse{collectors}, more...)}
}

// InTx implements inventory.Repository.
func (s *Store) InTx(ctx context.Context, fn func(inventory.Tx) error) error {
	// Set explicitly: a read must see what was committed while it waited for a
	// lock.
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(t pgx.Tx) error {
		return fn(&tx{reader: reader{t}, t: t, uses: s.uses})
	})
}

// InTxWith is InTx that also hands fn the transaction itself, so that the
// caller can write its audit record in it.
func (s *Store) InTxWith(ctx context.Context, fn func(inventory.Tx, pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(t pgx.Tx) error {
		return fn(&tx{reader: reader{t}, t: t, uses: s.uses}, t)
	})
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// reader holds the reads that work inside and outside a transaction.
type reader struct{ q querier }

type tx struct {
	reader
	t    pgx.Tx
	uses []SiteUse
}

const siteColumns = `id, slug, name, timezone, address, attributes, created_at, updated_at`

// nextVersion keeps updated_at strictly increasing, even if the clock steps
// back, because it is the row version.
const nextVersion = `updated_at = greatest(clock_timestamp(), updated_at + interval '1 microsecond')`

func scanSite(row pgx.CollectableRow) (inventory.Site, error) {
	var s inventory.Site
	var attributes []byte
	err := row.Scan(&s.ID, &s.Slug, &s.Name, &s.Timezone, &s.Address, &attributes, &s.CreatedAt, &s.UpdatedAt)
	s.Attributes, s.CreatedAt, s.UpdatedAt = attributes, s.CreatedAt.UTC(), s.UpdatedAt.UTC()
	return s, err
}

// one runs a statement that yields at most one row.
func one[T any](ctx context.Context, q querier, scan pgx.RowToFunc[T], sql string, args ...any) (T, error) {
	var zero T
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return zero, translate(err)
	}
	v, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, inventory.ErrNotFound
	}
	if err != nil {
		return zero, translate(err)
	}
	return v, nil
}

func value[T any](ctx context.Context, q querier, sql string, args ...any) (T, error) {
	return one(ctx, q, pgx.RowTo[T], sql, args...)
}

// translate turns what the database refuses into the errors of the module.
func translate(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return fmt.Errorf("inventory store: %w", err)
	}
	switch {
	case pg.ConstraintName == "ux_site__slug":
		return inventory.ErrSlugTaken
	case pg.ConstraintName == "ux_location__site_parent_name":
		return inventory.ErrNameTaken
	// What jsonb cannot hold: \u0000, lone surrogates, huge numbers. The other
	// values are validated before they get here.
	case pg.Code == "22P05" || pg.Code == "22P02" || pg.Code == "22003":
		return &inventory.ValidationError{Field: "attributes", Reason: "cannot be stored"}
	}
	return fmt.Errorf("inventory store: %w", err)
}

// listing appends the search filter, the position, the order and the limit to a
// SELECT with a WHERE clause on table, aliased t.
func listing(sql, table string, args []any, q inventory.PageQuery) (string, []any, error) {
	key, descending := strings.CutPrefix(string(q.Sort), "-")
	// The key becomes part of the statement: only known columns may pass.
	column, ok := map[inventory.Sort]string{
		inventory.SortName: "name", inventory.SortSlug: "slug", inventory.SortCreatedAt: "created_at",
	}[inventory.Sort(key)]
	if !ok {
		return "", nil, &inventory.ValidationError{Field: "sort", Reason: "is not a sort key of this list"}
	}
	direction, follows := "ASC", ">"
	if descending {
		direction, follows = "DESC", "<"
	}
	if q.Search != "" {
		args = append(args, q.Search)
		sql += fmt.Sprintf(" AND strpos(lower(t.name), lower($%d)) > 0", len(args))
	}
	if q.After != nil {
		// The position is read from the row, deleted or not: a sort value may be
		// too long for a cursor.
		args = append(args, *q.After)
		sql += fmt.Sprintf(" AND (t.%s, t.id) %s (SELECT a.%s, a.id FROM %s a WHERE a.id = $%d)",
			column, follows, column, table, len(args))
	}
	args = append(args, q.Limit)
	sql += fmt.Sprintf(" ORDER BY t.%s %s, t.id %s LIMIT $%d", column, direction, direction, len(args))
	return sql, args, nil
}

// GetSite implements inventory.Repository.
func (r reader) GetSite(ctx context.Context, id uuid.UUID) (inventory.Site, error) {
	return one(ctx, r.q, scanSite, `SELECT `+siteColumns+` FROM onm.site WHERE id = $1 AND deleted_at IS NULL`, id)
}

// ListSites implements inventory.Repository.
func (r reader) ListSites(ctx context.Context, q inventory.PageQuery) ([]inventory.Site, error) {
	sql, args, err := listing(`SELECT `+siteColumns+` FROM onm.site t WHERE t.deleted_at IS NULL`, "onm.site", nil, q)
	if err != nil {
		return nil, err
	}
	return list(ctx, r.q, scanSite, sql, args...)
}

func list[T any](ctx context.Context, q querier, scan pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, translate(err)
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, translate(err)
	}
	return out, nil
}

// siteCreation is the advisory lock of CountSitesForCreate.
const siteCreation = `SELECT pg_advisory_xact_lock(hashtextextended('onm.site/create', 0))`

func (t *tx) CountSitesForCreate(ctx context.Context) (int, error) {
	if _, err := t.t.Exec(ctx, siteCreation); err != nil {
		return 0, translate(err)
	}
	return value[int](ctx, t.q, `SELECT count(*)::int FROM onm.site WHERE deleted_at IS NULL`)
}

func (t *tx) LockSite(ctx context.Context, id uuid.UUID, forDelete bool) (inventory.Site, error) {
	// FOR UPDATE also conflicts with the key lock that a foreign key takes.
	strength := "FOR NO KEY UPDATE"
	if forDelete {
		strength = "FOR UPDATE"
	}
	return one(ctx, t.q, scanSite, `SELECT `+siteColumns+` FROM onm.site WHERE id = $1 AND deleted_at IS NULL `+strength, id)
}

func (t *tx) InsertSite(ctx context.Context, s inventory.Site) (inventory.Site, error) {
	return one(ctx, t.q, scanSite, `INSERT INTO onm.site (id, slug, name, timezone, address, attributes)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+siteColumns,
		s.ID, s.Slug, s.Name, s.Timezone, s.Address, string(s.Attributes))
}

func (t *tx) UpdateSite(ctx context.Context, s inventory.Site) (inventory.Site, error) {
	return one(ctx, t.q, scanSite, `UPDATE onm.site SET slug = $2, name = $3, timezone = $4, address = $5, attributes = $6, `+
		nextVersion+` WHERE id = $1 AND deleted_at IS NULL RETURNING `+siteColumns,
		s.ID, s.Slug, s.Name, s.Timezone, s.Address, string(s.Attributes))
}

func (t *tx) DeleteSite(ctx context.Context, id uuid.UUID) error {
	return t.softDelete(ctx, "onm.site", id)
}

func (t *tx) softDelete(ctx context.Context, table string, id uuid.UUID) error {
	tag, err := t.t.Exec(ctx, `UPDATE `+table+` SET deleted_at = clock_timestamp(), `+nextVersion+
		` WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return translate(err)
	}
	if tag.RowsAffected() == 0 {
		return inventory.ErrNotFound
	}
	return nil
}

func (t *tx) SiteInUse(ctx context.Context, id uuid.UUID) (bool, error) {
	for _, use := range t.uses {
		if used, err := use(ctx, t.t, id); err != nil || used {
			return used, err
		}
	}
	return false, nil
}

func (t *tx) SiteHasLocations(ctx context.Context, id uuid.UUID) (bool, error) {
	return value[bool](ctx, t.q, `SELECT EXISTS (SELECT 1 FROM onm.location WHERE site_id = $1 AND deleted_at IS NULL)`, id)
}
