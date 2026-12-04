// Package inventory is the inventory module. This part covers sites and their
// location trees (SPEC-001 §4.2, ADR-012).
//
// Service holds the rules; internal/inventory/store implements Repository on
// PostgreSQL. Deletes are soft (SPEC-001 §3.3). The service does not check
// permissions, does not audit and does not limit the number of sites.
package inventory

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// DefaultSiteID is site #1, seeded by migration 0002.
var DefaultSiteID = uuid.MustParse("00000000-0000-7000-8000-000000000001")

var (
	// ErrNotFound is returned for a site or location that does not exist or is
	// deleted.
	ErrNotFound = errors.New("not found")
	// ErrSlugTaken is returned when another active site has the slug.
	ErrSlugTaken = errors.New("slug is already used by another site")
	// ErrNameTaken is returned when an active sibling location has the name.
	ErrNameTaken = errors.New("name is already used by a sibling location")
	// ErrSiteInUse is returned for the delete of a site that others refer to,
	// such as one with collectors.
	ErrSiteInUse = errors.New("site is still in use")
	// ErrHasLocations is returned for the delete of a site with locations.
	ErrHasLocations = errors.New("site still has locations")
	// ErrHasChildren is returned for the delete of a location with children.
	ErrHasChildren = errors.New("location still has child locations")
	// ErrSiteNotFound is returned for a new location whose site does not exist
	// or is deleted.
	ErrSiteNotFound = errors.New("site of the location does not exist")
	// ErrInvalidParent is returned for a parent location that does not exist, is
	// deleted or belongs to another site.
	ErrInvalidParent = errors.New("parent location does not exist in this site")
	// ErrCycle is returned for a move of a location below itself.
	ErrCycle = errors.New("a location cannot be placed below itself")
)

// ValidationError reports a value that may not be stored. It never repeats the
// value.
type ValidationError struct{ Field, Reason string }

func (e *ValidationError) Error() string { return e.Field + ": " + e.Reason }

// Site is one site.
type Site struct {
	ID       uuid.UUID
	Slug     string
	Name     string
	Timezone string
	Address  *string
	// Attributes is a JSON object.
	Attributes json.RawMessage
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Version is the row version for entity tags (SPEC-005 D12). It grows with
// every update of the site.
func (s Site) Version() int64 { return s.UpdatedAt.UnixMicro() }

// NewSite describes a site to create. An empty Timezone means UTC and empty
// Attributes an empty object.
type NewSite struct {
	Slug       string
	Name       string
	Timezone   string
	Address    *string
	Attributes json.RawMessage
}

// SiteChanges is a partial update: nil fields keep their value.
type SiteChanges struct {
	Slug, Name, Timezone *string
	// SetAddress replaces the address with Address, where nil clears it.
	SetAddress bool
	Address    *string
	// Attributes, if not nil, replaces the whole object.
	Attributes json.RawMessage
}

// LocationKind is the kind of a location.
type LocationKind string

// The kinds of SPEC-001 §4.2.
const (
	KindBuilding LocationKind = "building"
	KindFloor    LocationKind = "floor"
	KindRoom     LocationKind = "room"
	KindRack     LocationKind = "rack"
	KindOther    LocationKind = "other"
)

// Location is one node of the location tree of a site.
type Location struct {
	ID       uuid.UUID
	SiteID   uuid.UUID
	ParentID *uuid.UUID
	Name     string
	Kind     LocationKind
	// Path is computed from the names, root first: "HQ / Floor 2 / Rack A".
	Path      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Version is the row version for entity tags. It grows with every update of this
// location, but not when an ancestor is renamed or moved, which changes Path.
func (l Location) Version() int64 { return l.UpdatedAt.UnixMicro() }

// NewLocation describes a location to create.
type NewLocation struct {
	SiteID   uuid.UUID
	ParentID *uuid.UUID
	Name     string
	Kind     LocationKind
}

// LocationChanges is a partial update: nil fields keep their value. A location
// never changes its site.
type LocationChanges struct {
	Name *string
	Kind *LocationKind
	// SetParent moves the location below ParentID, where nil makes it a root.
	SetParent bool
	ParentID  *uuid.UUID
}

// Page bounds of lists (SPEC-005 D9).
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// Sort is a sort key; a leading "-" sorts descending. The empty value sorts by
// name. Equal keys are ordered by id.
type Sort string

// The sort keys of the API. SortSlug applies to sites only.
const (
	SortName      Sort = "name"
	SortSlug      Sort = "slug"
	SortCreatedAt Sort = "created_at"
)

// PageQuery selects a page of a list.
type PageQuery struct {
	// Search keeps the entries whose name contains it, ignoring case.
	Search string
	Sort   Sort
	// After is Page.Next of the previous page of the same listing.
	After *uuid.UUID
	// Limit is the page size; 0 means DefaultLimit, more than MaxLimit is cut.
	Limit int
}

// LocationQuery selects locations; nil and empty filters match all.
type LocationQuery struct {
	PageQuery
	SiteID   *uuid.UUID
	ParentID *uuid.UUID
	Kind     LocationKind
}

// Page is one page of a list.
type Page[T any] struct {
	Items []T
	// Next is set while more entries follow.
	Next *uuid.UUID
}
