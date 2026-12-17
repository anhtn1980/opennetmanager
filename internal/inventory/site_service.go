package inventory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // time zone names are checked alike on every host
	"unicode/utf8"

	"github.com/google/uuid"
)

// Length limits in characters, as in api/openapi.yaml.
const (
	maxName     = 120
	maxTimezone = 64
	maxAddress  = 500
	maxPath     = 600
)

var slugPattern = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// Service reads and writes sites and locations.
type Service struct{ repo Repository }

// NewService returns a service on repo.
func NewService(repo Repository) *Service { return &Service{repo: repo} }

// SitePrecondition inspects the state a write is about to replace, while other
// writes of the site wait. Its error aborts the write and is returned. Handlers
// use it to enforce If-Match.
type SitePrecondition func(current Site) error

// LocationPrecondition is SitePrecondition for a location. current.Path is the
// path before the write.
type LocationPrecondition func(current Location) error

// CreateCheck decides, from the number of active sites, whether one more may be
// created. Concurrent creations wait for each other.
type CreateCheck func(activeSites int) error

// GetSite returns an active site.
func (s *Service) GetSite(ctx context.Context, id uuid.UUID) (Site, error) {
	return s.repo.GetSite(ctx, id)
}

// ListSites returns a page of the active sites.
func (s *Service) ListSites(ctx context.Context, q PageQuery) (Page[Site], error) {
	if err := q.normalize(SortName, SortSlug, SortCreatedAt); err != nil {
		return Page[Site]{}, err
	}
	limit := q.Limit
	q.Limit++ // one more tells whether another page follows
	items, err := s.repo.ListSites(ctx, q)
	if err != nil {
		return Page[Site]{}, err
	}
	return page(items, limit, func(x Site) uuid.UUID { return x.ID }), nil
}

// CreateSite creates a site. Every check must pass.
func (s *Service) CreateSite(ctx context.Context, in NewSite, checks ...CreateCheck) (Site, error) {
	if _, err := newSite(in); err != nil {
		return Site{}, err
	}
	var out Site
	err := s.repo.InTx(ctx, func(tx Tx) error {
		var err error
		out, err = CreateSiteIn(ctx, tx, in, checks...)
		return err
	})
	if err != nil {
		return Site{}, err
	}
	return out, nil
}

// CreateSiteIn is CreateSite inside tx, for a caller that writes more, such as
// an audit record, in the same transaction.
func CreateSiteIn(ctx context.Context, tx Tx, in NewSite, checks ...CreateCheck) (Site, error) {
	site, err := newSite(in)
	if err != nil {
		return Site{}, err
	}
	n, err := tx.CountSitesForCreate(ctx)
	if err != nil {
		return Site{}, err
	}
	for _, check := range checks {
		if err := check(n); err != nil {
			return Site{}, err
		}
	}
	return tx.InsertSite(ctx, site)
}

// UpdateSite changes an active site.
func (s *Service) UpdateSite(ctx context.Context, id uuid.UUID, c SiteChanges, conditions ...SitePrecondition) (Site, error) {
	var out Site
	err := s.repo.InTx(ctx, func(tx Tx) error {
		var err error
		out, err = UpdateSiteIn(ctx, tx, id, c, conditions...)
		return err
	})
	if err != nil {
		return Site{}, err
	}
	return out, nil
}

// UpdateSiteIn is UpdateSite inside tx, for a caller that writes more, such as
// an audit record, in the same transaction.
func UpdateSiteIn(ctx context.Context, tx Tx, id uuid.UUID, c SiteChanges, conditions ...SitePrecondition) (Site, error) {
	site, err := tx.LockSite(ctx, id, false)
	if err != nil {
		return Site{}, err
	}
	for _, condition := range conditions {
		if err := condition(site); err != nil {
			return Site{}, err
		}
	}
	set(&site.Slug, c.Slug)
	set(&site.Name, c.Name)
	set(&site.Timezone, c.Timezone)
	if c.SetAddress {
		site.Address = c.Address
	}
	if c.Attributes != nil {
		site.Attributes = c.Attributes
	}
	if err := validateSite(site); err != nil {
		return Site{}, err
	}
	return tx.UpdateSite(ctx, site)
}

// DeleteSite soft-deletes a site that nothing refers to: no collectors or other
// users, and no active locations.
func (s *Service) DeleteSite(ctx context.Context, id uuid.UUID, conditions ...SitePrecondition) error {
	return s.repo.InTx(ctx, func(tx Tx) error {
		_, err := DeleteSiteIn(ctx, tx, id, conditions...)
		return err
	})
}

// DeleteSiteIn is DeleteSite inside tx. It returns the site as it was.
func DeleteSiteIn(ctx context.Context, tx Tx, id uuid.UUID, conditions ...SitePrecondition) (Site, error) {
	site, err := tx.LockSite(ctx, id, true)
	if err != nil {
		return Site{}, err
	}
	for _, condition := range conditions {
		if err := condition(site); err != nil {
			return Site{}, err
		}
	}
	if used, err := tx.SiteInUse(ctx, id); err != nil || used {
		return Site{}, orElse(err, ErrSiteInUse)
	}
	if has, err := tx.SiteHasLocations(ctx, id); err != nil || has {
		return Site{}, orElse(err, ErrHasLocations)
	}
	return site, tx.DeleteSite(ctx, id)
}

// GetLocation returns an active location.
func (s *Service) GetLocation(ctx context.Context, id uuid.UUID) (Location, error) {
	return s.repo.GetLocation(ctx, id)
}

// ListLocations returns a page of the active locations.
func (s *Service) ListLocations(ctx context.Context, q LocationQuery) (Page[Location], error) {
	if err := q.normalize(SortName, SortCreatedAt); err != nil {
		return Page[Location]{}, err
	}
	if q.Kind != "" {
		if err := validateKind(q.Kind); err != nil {
			return Page[Location]{}, err
		}
	}
	limit := q.Limit
	q.Limit++
	items, err := s.repo.ListLocations(ctx, q)
	if err != nil {
		return Page[Location]{}, err
	}
	return page(items, limit, func(x Location) uuid.UUID { return x.ID }), nil
}

// CreateLocation creates a location in an active site.
func (s *Service) CreateLocation(ctx context.Context, in NewLocation) (Location, error) {
	if _, err := newLocation(in); err != nil {
		return Location{}, err
	}
	var out Location
	err := s.repo.InTx(ctx, func(tx Tx) error {
		var err error
		out, err = CreateLocationIn(ctx, tx, in)
		return err
	})
	if err != nil {
		return Location{}, err
	}
	return out, nil
}

// CreateLocationIn is CreateLocation inside tx.
func CreateLocationIn(ctx context.Context, tx Tx, in NewLocation) (Location, error) {
	l, err := newLocation(in)
	if err != nil {
		return Location{}, err
	}
	if _, err := tx.LockSite(ctx, l.SiteID, false); err != nil {
		return Location{}, replaceNotFound(err, ErrSiteNotFound)
	}
	if err := checkParent(ctx, tx, l); err != nil {
		return Location{}, err
	}
	if _, err := tx.InsertLocation(ctx, l); err != nil {
		return Location{}, err
	}
	return checkPaths(ctx, tx, l.ID)
}

// UpdateLocation renames, retypes or moves an active location. A rename or a
// move also gives everything below it a new version, because their paths change.
func (s *Service) UpdateLocation(ctx context.Context, id uuid.UUID, c LocationChanges, conditions ...LocationPrecondition) (Location, error) {
	var out Location
	err := s.repo.InTx(ctx, func(tx Tx) error {
		var err error
		out, err = UpdateLocationIn(ctx, tx, id, c, conditions...)
		return err
	})
	if err != nil {
		return Location{}, err
	}
	return out, nil
}

// UpdateLocationIn is UpdateLocation inside tx.
func UpdateLocationIn(ctx context.Context, tx Tx, id uuid.UUID, c LocationChanges, conditions ...LocationPrecondition) (Location, error) {
	var out Location
	err := withLocation(ctx, tx, id, conditions, func(l Location) error {
		before := l
		set(&l.Name, c.Name)
		set(&l.Kind, c.Kind)
		if c.SetParent {
			l.ParentID = c.ParentID
		}
		if err := validateLocation(l); err != nil {
			return err
		}
		if c.SetParent && l.ParentID != nil {
			if err := checkParent(ctx, tx, l); err != nil {
				return err
			}
			below, err := tx.IsWithin(ctx, *l.ParentID, l.ID)
			if err != nil || below {
				return orElse(err, ErrCycle)
			}
		}
		if _, err := tx.UpdateLocation(ctx, l); err != nil {
			return err
		}
		if l.Name != before.Name || !sameID(l.ParentID, before.ParentID) {
			if err := tx.TouchDescendants(ctx, l.ID); err != nil {
				return err
			}
		}
		var err error
		out, err = checkPaths(ctx, tx, l.ID)
		return err
	})
	return out, err
}

// DeleteLocation soft-deletes a location without active children.
func (s *Service) DeleteLocation(ctx context.Context, id uuid.UUID, conditions ...LocationPrecondition) error {
	return s.repo.InTx(ctx, func(tx Tx) error {
		_, err := DeleteLocationIn(ctx, tx, id, conditions...)
		return err
	})
}

// DeleteLocationIn is DeleteLocation inside tx. It returns the location as it
// was.
func DeleteLocationIn(ctx context.Context, tx Tx, id uuid.UUID, conditions ...LocationPrecondition) (Location, error) {
	var out Location
	err := withLocation(ctx, tx, id, conditions, func(l Location) error {
		if has, err := tx.LocationHasChildren(ctx, id); err != nil || has {
			return orElse(err, ErrHasChildren)
		}
		out = l
		return tx.DeleteLocation(ctx, id)
	})
	return out, err
}

// newSite validates in and gives the site a new id.
func newSite(in NewSite) (Site, error) {
	site := Site{Slug: in.Slug, Name: in.Name, Timezone: in.Timezone, Address: in.Address, Attributes: in.Attributes}
	if site.Timezone == "" {
		site.Timezone = "UTC"
	}
	if len(site.Attributes) == 0 {
		site.Attributes = json.RawMessage(`{}`)
	}
	if err := validateSite(site); err != nil {
		return Site{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Site{}, fmt.Errorf("site id: %w", err)
	}
	site.ID = id
	return site, nil
}

// newLocation validates in and gives the location a new id.
func newLocation(in NewLocation) (Location, error) {
	l := Location{SiteID: in.SiteID, ParentID: in.ParentID, Name: in.Name, Kind: in.Kind}
	if err := validateLocation(l); err != nil {
		return Location{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Location{}, fmt.Errorf("location id: %w", err)
	}
	l.ID = id
	return l, nil
}

// withLocation runs write while tx holds the lock of the location's site, so
// that the tree does not change under it.
func withLocation(ctx context.Context, tx Tx, id uuid.UUID, conditions []LocationPrecondition, write func(Location) error) error {
	l, err := tx.GetLocation(ctx, id)
	if err != nil {
		return err
	}
	if _, err := tx.LockSite(ctx, l.SiteID, false); err != nil {
		return err
	}
	// Read again: it may have changed while this waited for the lock.
	if l, err = tx.GetLocation(ctx, id); err != nil {
		return err
	}
	for _, condition := range conditions {
		if err := condition(l); err != nil {
			return err
		}
	}
	return write(l)
}

// checkParent enforces that the parent is active and in the same site
// (SPEC-001 §3.4, AC-9).
func checkParent(ctx context.Context, tx Tx, l Location) error {
	if l.ParentID == nil {
		return nil
	}
	parent, err := tx.GetLocation(ctx, *l.ParentID)
	if err != nil {
		return replaceNotFound(err, ErrInvalidParent)
	}
	if parent.SiteID != l.SiteID {
		return ErrInvalidParent
	}
	return nil
}

// checkPaths rejects a write that made a display path too long for the API and
// returns the written location.
func checkPaths(ctx context.Context, tx Tx, id uuid.UUID) (Location, error) {
	n, err := tx.LongestPath(ctx, id)
	if err != nil {
		return Location{}, err
	}
	if n > maxPath {
		return Location{}, &ValidationError{"name", fmt.Sprintf("makes a location path longer than %d characters", maxPath)}
	}
	return tx.GetLocation(ctx, id)
}

func validateSite(s Site) error {
	if !slugPattern.MatchString(s.Slug) {
		return &ValidationError{"slug", "must be 1 to 40 of a-z, 0-9 and -"}
	}
	if err := validateText("name", s.Name, 1, maxName); err != nil {
		return err
	}
	if err := validateText("timezone", s.Timezone, 1, maxTimezone); err != nil {
		return err
	}
	// "Local" would mean the zone of whatever host reads it.
	if _, err := time.LoadLocation(s.Timezone); err != nil || s.Timezone == "Local" {
		return &ValidationError{"timezone", "is not an IANA time zone name"}
	}
	if s.Address != nil {
		if err := validateText("address", *s.Address, 0, maxAddress); err != nil {
			return err
		}
	}
	if !utf8.Valid(s.Attributes) || !json.Valid(s.Attributes) || !bytes.HasPrefix(bytes.TrimSpace(s.Attributes), []byte("{")) {
		return &ValidationError{"attributes", "must be a JSON object"}
	}
	return nil
}

func validateLocation(l Location) error {
	if err := validateText("name", l.Name, 1, maxName); err != nil {
		return err
	}
	return validateKind(l.Kind)
}

func validateKind(k LocationKind) error {
	switch k {
	case KindBuilding, KindFloor, KindRoom, KindRack, KindOther:
		return nil
	}
	return &ValidationError{"kind", "must be building, floor, room, rack or other"}
}

func validateText(field, v string, minLen, maxLen int) error {
	if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
		return &ValidationError{field, "must be UTF-8 text without NUL characters"}
	}
	if n := utf8.RuneCountInString(v); n < minLen || n > maxLen {
		return &ValidationError{field, fmt.Sprintf("must be %d to %d characters long", minLen, maxLen)}
	}
	return nil
}

func (q *PageQuery) normalize(allowed ...Sort) error {
	if q.Sort == "" {
		q.Sort = SortName
	}
	if !slices.Contains(allowed, Sort(strings.TrimPrefix(string(q.Sort), "-"))) {
		return &ValidationError{"sort", "is not a sort key of this list"}
	}
	if q.Search != "" {
		if err := validateText("q", q.Search, 1, 100); err != nil {
			return err
		}
	}
	switch {
	case q.Limit <= 0:
		q.Limit = DefaultLimit
	case q.Limit > MaxLimit:
		q.Limit = MaxLimit
	}
	return nil
}

func page[T any](items []T, limit int, id func(T) uuid.UUID) Page[T] {
	if len(items) <= limit {
		return Page[T]{Items: items}
	}
	next := id(items[limit-1])
	return Page[T]{Items: items[:limit], Next: &next}
}

func sameID(a, b *uuid.UUID) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

// orElse returns err, or otherwise when there is none.
func orElse(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

func replaceNotFound(err, with error) error {
	if errors.Is(err, ErrNotFound) {
		return with
	}
	return err
}
