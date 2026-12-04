package inventory

import (
	"context"

	"github.com/google/uuid"
)

// Repository stores sites and locations. Reads see active rows only and return
// ErrNotFound for a missing one.
type Repository interface {
	GetSite(ctx context.Context, id uuid.UUID) (Site, error)
	// ListSites and ListLocations return up to q.Limit rows following q.After.
	ListSites(ctx context.Context, q PageQuery) ([]Site, error)
	GetLocation(ctx context.Context, id uuid.UUID) (Location, error)
	ListLocations(ctx context.Context, q LocationQuery) ([]Location, error)
	// InTx runs fn in one READ COMMITTED transaction and commits it if fn
	// returns nil.
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx is the write side of Repository. Writes set updated_at to a value later
// than the previous one and return ErrSlugTaken, ErrNameTaken or a
// *ValidationError for what the database refuses.
type Tx interface {
	// CountSitesForCreate returns the number of active sites and makes other
	// transactions that call it wait until this one ends.
	CountSitesForCreate(ctx context.Context) (int, error)
	// LockSite returns an active site and locks it until the transaction ends.
	// Every write of a site or of its locations takes this lock first.
	// forDelete also holds off new rows that refer to the site.
	LockSite(ctx context.Context, id uuid.UUID, forDelete bool) (Site, error)
	InsertSite(ctx context.Context, s Site) (Site, error)
	UpdateSite(ctx context.Context, s Site) (Site, error)
	DeleteSite(ctx context.Context, id uuid.UUID) error
	// SiteInUse reports whether other modules still refer to the site.
	SiteInUse(ctx context.Context, id uuid.UUID) (bool, error)
	SiteHasLocations(ctx context.Context, id uuid.UUID) (bool, error)

	GetLocation(ctx context.Context, id uuid.UUID) (Location, error)
	InsertLocation(ctx context.Context, l Location) (Location, error)
	UpdateLocation(ctx context.Context, l Location) (Location, error)
	DeleteLocation(ctx context.Context, id uuid.UUID) error
	// TouchDescendants advances updated_at of every active location below id.
	TouchDescendants(ctx context.Context, id uuid.UUID) error
	LocationHasChildren(ctx context.Context, id uuid.UUID) (bool, error)
	// IsWithin reports whether location id is ancestor or lies below it.
	IsWithin(ctx context.Context, id, ancestor uuid.UUID) (bool, error)
	// LongestPath returns the length in characters of the longest path of the
	// location and everything below it.
	LongestPath(ctx context.Context, id uuid.UUID) (int, error)
}
