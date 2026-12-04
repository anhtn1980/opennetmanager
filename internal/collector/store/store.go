// Package store reads collectors from PostgreSQL.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/collector"
)

// Store reads collectors through one pool.
type Store struct{ pool *pgxpool.Pool }

// New returns a store on the application pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool} }

const selectCollector = `SELECT id, num, site_id, name, kind, status, version, cert_fingerprint,
	enrolled_at, last_seen_at, buffered_backlog, created_at, updated_at FROM onm.collector`

func scan(row pgx.CollectableRow) (collector.Collector, error) {
	var c collector.Collector
	var kind, status string
	err := row.Scan(&c.ID, &c.Num, &c.SiteID, &c.Name, &kind, &status, &c.Version, &c.CertFingerprint,
		&c.EnrolledAt, &c.LastSeenAt, &c.BufferedBacklog, &c.CreatedAt, &c.UpdatedAt)
	c.Kind, c.Status = collector.Kind(kind), collector.Status(status)
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	return c, err
}

// Get returns a collector, or collector.ErrNotFound.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (collector.Collector, error) {
	rows, err := s.pool.Query(ctx, selectCollector+` WHERE id = $1`, id)
	if err != nil {
		return collector.Collector{}, fmt.Errorf("collector store: %w", err)
	}
	c, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return collector.Collector{}, collector.ErrNotFound
	}
	if err != nil {
		return collector.Collector{}, fmt.Errorf("collector store: %w", err)
	}
	return c, nil
}

// List returns the collectors of a site, ordered by number.
func (s *Store) List(ctx context.Context, siteID uuid.UUID) ([]collector.Collector, error) {
	rows, err := s.pool.Query(ctx, selectCollector+` WHERE site_id = $1 ORDER BY num`, siteID)
	if err != nil {
		return nil, fmt.Errorf("collector store: %w", err)
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, fmt.Errorf("collector store: %w", err)
	}
	return out, nil
}

// SiteInUse reports whether a collector belongs to the site. The inventory store
// calls it in the transaction that deletes a site.
func SiteInUse(ctx context.Context, tx pgx.Tx, siteID uuid.UUID) (bool, error) {
	var used bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM onm.collector WHERE site_id = $1)`, siteID).Scan(&used)
	if err != nil {
		return false, fmt.Errorf("collector store: %w", err)
	}
	return used, nil
}
