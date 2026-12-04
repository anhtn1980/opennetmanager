package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/inventory"
)

// maxDepth ends the walks of the tree should it ever contain a cycle. It is far
// more than the path length limit of the service allows.
const maxDepth = "1000"

// locationSelect reads locations, aliased t, with their display path.
const locationSelect = `SELECT t.id, t.site_id, t.parent_id, t.name, t.kind, t.created_at, t.updated_at,
	(WITH RECURSIVE up AS (
		SELECT t.parent_id AS next, t.name, 0 AS depth
		UNION ALL
		SELECT p.parent_id, p.name, up.depth + 1 FROM onm.location p JOIN up ON p.id = up.next
		WHERE up.depth < ` + maxDepth + `
	) SELECT string_agg(up.name, ' / ' ORDER BY up.depth DESC) FROM up) AS path
	FROM onm.location t WHERE t.deleted_at IS NULL`

func scanLocation(row pgx.CollectableRow) (inventory.Location, error) {
	var l inventory.Location
	var kind string
	err := row.Scan(&l.ID, &l.SiteID, &l.ParentID, &l.Name, &kind, &l.CreatedAt, &l.UpdatedAt, &l.Path)
	l.Kind, l.CreatedAt, l.UpdatedAt = inventory.LocationKind(kind), l.CreatedAt.UTC(), l.UpdatedAt.UTC()
	return l, err
}

// GetLocation implements inventory.Repository.
func (r reader) GetLocation(ctx context.Context, id uuid.UUID) (inventory.Location, error) {
	return one(ctx, r.q, scanLocation, locationSelect+` AND t.id = $1`, id)
}

// ListLocations implements inventory.Repository.
func (r reader) ListLocations(ctx context.Context, q inventory.LocationQuery) ([]inventory.Location, error) {
	sql, args, err := listing(locationSelect+`
		AND ($1::uuid IS NULL OR t.site_id = $1)
		AND ($2::uuid IS NULL OR t.parent_id = $2)
		AND ($3::text = '' OR t.kind = $3)`,
		"onm.location", []any{q.SiteID, q.ParentID, string(q.Kind)}, q.PageQuery)
	if err != nil {
		return nil, err
	}
	return list(ctx, r.q, scanLocation, sql, args...)
}

// written is the id returned by a write of a location.
func (t *tx) written(ctx context.Context, l inventory.Location, sql string, args ...any) (inventory.Location, error) {
	if _, err := value[uuid.UUID](ctx, t.q, sql+` RETURNING id`, args...); err != nil {
		return inventory.Location{}, err
	}
	return t.GetLocation(ctx, l.ID)
}

func (t *tx) InsertLocation(ctx context.Context, l inventory.Location) (inventory.Location, error) {
	return t.written(ctx, l, `INSERT INTO onm.location (id, site_id, parent_id, name, kind) VALUES ($1, $2, $3, $4, $5)`,
		l.ID, l.SiteID, l.ParentID, l.Name, string(l.Kind))
}

func (t *tx) UpdateLocation(ctx context.Context, l inventory.Location) (inventory.Location, error) {
	return t.written(ctx, l, `UPDATE onm.location SET parent_id = $2, name = $3, kind = $4, `+nextVersion+
		` WHERE id = $1 AND deleted_at IS NULL`, l.ID, l.ParentID, l.Name, string(l.Kind))
}

func (t *tx) DeleteLocation(ctx context.Context, id uuid.UUID) error {
	return t.softDelete(ctx, "onm.location", id)
}

func (t *tx) TouchDescendants(ctx context.Context, id uuid.UUID) error {
	_, err := t.t.Exec(ctx, `WITH RECURSIVE sub AS (
			SELECT id, site_id FROM onm.location WHERE id = $1
			UNION
			SELECT c.id, c.site_id FROM onm.location c JOIN sub ON c.site_id = sub.site_id AND c.parent_id = sub.id
			WHERE c.deleted_at IS NULL
		) UPDATE onm.location SET `+nextVersion+` WHERE id IN (SELECT id FROM sub WHERE id <> $1)`, id)
	if err != nil {
		return translate(err)
	}
	return nil
}

func (t *tx) LocationHasChildren(ctx context.Context, id uuid.UUID) (bool, error) {
	// The site filter lets the unique index serve the lookup.
	return value[bool](ctx, t.q, `SELECT EXISTS (SELECT 1 FROM onm.location p JOIN onm.location c
		ON c.site_id = p.site_id AND c.parent_id = p.id WHERE p.id = $1 AND c.deleted_at IS NULL)`, id)
}

func (t *tx) IsWithin(ctx context.Context, id, ancestor uuid.UUID) (bool, error) {
	// UNION, not UNION ALL: the walk ends even on a cycle.
	return value[bool](ctx, t.q, `WITH RECURSIVE up AS (
			SELECT id, parent_id FROM onm.location WHERE id = $1
			UNION
			SELECT p.id, p.parent_id FROM onm.location p JOIN up ON p.id = up.parent_id
		) SELECT EXISTS (SELECT 1 FROM up WHERE id = $2)`, id, ancestor)
}

func (t *tx) LongestPath(ctx context.Context, id uuid.UUID) (int, error) {
	start, err := t.GetLocation(ctx, id)
	if err != nil {
		return 0, err
	}
	return value[int](ctx, t.q, `WITH RECURSIVE sub AS (
			SELECT id, site_id, char_length($2::text) AS length, 0 AS depth FROM onm.location WHERE id = $1
			UNION ALL
			SELECT c.id, c.site_id, sub.length + 3 + char_length(c.name), sub.depth + 1
			FROM onm.location c JOIN sub ON c.site_id = sub.site_id AND c.parent_id = sub.id
			WHERE c.deleted_at IS NULL AND sub.depth < `+maxDepth+`
		) SELECT max(length)::int FROM sub`, id, start.Path)
}
