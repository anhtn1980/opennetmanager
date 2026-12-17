package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/sites"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/sites"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/audit"
	collectorstore "github.com/anhtn1980/opennetmanager/internal/collector/store"
	"github.com/anhtn1980/opennetmanager/internal/inventory"
	inventorystore "github.com/anhtn1980/opennetmanager/internal/inventory/store"
	schedulerstore "github.com/anhtn1980/opennetmanager/internal/scheduler/store"
)

func init() { RegisterHandlers("sites", mountSites) }

type sitesOperations struct {
	db      *inventorystore.Store
	service *inventory.Service
	audit   *audit.Writer
	cursor  *httpx.CursorCodec
}

func mountSites(mux Mux, d Deps) {
	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		panic(err)
	}
	// A site with collectors, job definitions or unfinished runs is in use.
	db := inventorystore.New(d.App, collectorstore.SiteInUse, schedulerstore.SiteInUse)
	s := &sitesOperations{db: db, service: inventory.NewService(db), audit: d.Audit, cursor: httpx.NewRandomCursorCodec()}
	api.HandlerWithOptions(handler.Handler{Problems: problems, Operations: handler.Operations{
		ListSites: s.listSites, CreateSite: s.createSite, GetSite: s.getSite, UpdateSite: s.updateSite, DeleteSite: s.deleteSite,
		ListLocations: s.listLocations, CreateLocation: s.createLocation, GetLocation: s.getLocation,
		UpdateLocation: s.updateLocation, DeleteLocation: s.deleteLocation,
	}}, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: problems.BindError})
}

// pageCursor is the position after the last entry of a page.
type pageCursor struct {
	ID uuid.UUID `json:"i"`
}

func field(pointer, code, message string) error {
	return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: pointer, Code: code, Message: message}}}
}

func conflict(pointer, code, message string) error {
	p := &httpx.Problem{Code: httpx.CodeConflict, Detail: message}
	if pointer != "" {
		p.Errors = []httpx.FieldError{{Pointer: pointer, Code: code, Message: message}}
	}
	return p
}

// errSecondSite is the single-site guard of v1 (OQ-14, ADR-016).
var errSecondSite = errors.New("v1 runs one active site")

// sitesProblem maps the errors of the inventory service to the contract.
func sitesProblem(err error) error {
	var invalid *inventory.ValidationError
	switch {
	case errors.As(err, &invalid):
		pointer := "#/body/" + invalid.Field
		if invalid.Field == "sort" {
			pointer = "#/query/sort"
		}
		return field(pointer, "invalid", invalid.Reason)
	case errors.Is(err, inventory.ErrNotFound):
		return &httpx.Problem{Code: httpx.CodeNotFound}
	case errors.Is(err, inventory.ErrSlugTaken):
		return conflict("#/body/slug", "taken", "is already used by another site")
	case errors.Is(err, inventory.ErrNameTaken):
		return conflict("#/body/name", "taken", "is already used by a sibling location")
	case errors.Is(err, errSecondSite):
		return conflict("", "", "this version runs one active site")
	case errors.Is(err, inventory.ErrSiteInUse):
		return conflict("", "", "the site still has collectors, job definitions or unfinished runs")
	case errors.Is(err, inventory.ErrHasLocations):
		return conflict("", "", "the site still has locations")
	case errors.Is(err, inventory.ErrHasChildren):
		return conflict("", "", "the location still has child locations")
	case errors.Is(err, inventory.ErrSiteNotFound):
		return field("#/body/site_id", "not-found", "is not an active site")
	case errors.Is(err, inventory.ErrInvalidParent):
		return field("#/body/parent_id", "invalid", "must be an active location of the same site")
	case errors.Is(err, inventory.ErrCycle):
		return field("#/body/parent_id", "cycle", "cannot be the location itself or below it")
	}
	return err
}

// write runs fn in one transaction with the audit record it returns.
func (s *sitesOperations) write(ctx context.Context, fn func(inventory.Tx) (audit.Record, error)) error {
	return sitesProblem(s.db.InTxWith(ctx, func(t inventory.Tx, tx pgx.Tx) error {
		record, err := fn(t)
		if err != nil {
			return err
		}
		return s.audit.WriteTx(ctx, tx, record)
	}))
}

// siteEvent is the audit record of a write by the request's principal.
func siteEvent(r *http.Request, action, target string, id uuid.UUID, details any) (audit.Record, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return audit.Record{}, err
	}
	record := authEvent(r, p.UserID, action, "success")
	record.TargetType, record.TargetID = target, &id
	record.Details, err = json.Marshal(details)
	return record, err
}

// siteIfMatch is the If-Match check of a write, run on the row as the
// transaction locked it (#76 finding 8).
func siteIfMatch(r *http.Request, version int64) error {
	return httpx.CheckIfMatch(r.Header, httpx.VersionETag(version))
}

func (s *sitesOperations) after(r *http.Request) (*uuid.UUID, error) {
	raw := r.URL.Query().Get("cursor")
	if raw == "" {
		return nil, nil
	}
	var c pageCursor
	if err := s.cursor.Decode(httpx.CursorScope(r), raw, &c); err != nil {
		return nil, err
	}
	return &c.ID, nil
}

func (s *sitesOperations) next(r *http.Request, id *uuid.UUID) (*string, error) {
	if id == nil {
		return nil, nil
	}
	next, err := s.cursor.Encode(httpx.CursorScope(r), pageCursor{ID: *id})
	return &next, err
}

func (s *sitesOperations) pageQuery(r *http.Request, q *string, sort string) (inventory.PageQuery, error) {
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return inventory.PageQuery{}, err
	}
	after, err := s.after(r)
	if err != nil {
		return inventory.PageQuery{}, err
	}
	out := inventory.PageQuery{Sort: inventory.Sort(sort), After: after, Limit: limit}
	if q != nil {
		out.Search = *q
	}
	return out, nil
}

func apiSite(site inventory.Site) (api.Site, string) {
	out := api.Site{Address: site.Address, Attributes: map[string]any{}, CreatedAt: &site.CreatedAt, Id: &site.ID,
		Name: site.Name, Slug: site.Slug, Timezone: site.Timezone, UpdatedAt: &site.UpdatedAt}
	_ = json.Unmarshal(site.Attributes, &out.Attributes)
	return out, httpx.VersionETag(site.Version())
}

func apiLocation(l inventory.Location) (api.Location, string) {
	return api.Location{CreatedAt: &l.CreatedAt, Id: &l.ID, Kind: api.LocationKind(l.Kind), Name: l.Name, ParentId: l.ParentID,
		Path: &l.Path, SiteId: l.SiteID, UpdatedAt: &l.UpdatedAt}, httpx.VersionETag(l.Version())
}

func (s *sitesOperations) listSites(r *http.Request, params api.ListSitesParams) (api.SitePage, error) {
	var sort string
	if params.Sort != nil {
		sort = string(*params.Sort)
	}
	q, err := s.pageQuery(r, params.Q, sort)
	if err != nil {
		return api.SitePage{}, err
	}
	page, err := s.service.ListSites(r.Context(), q)
	if err != nil {
		return api.SitePage{}, sitesProblem(err)
	}
	next, err := s.next(r, page.Next)
	if err != nil {
		return api.SitePage{}, err
	}
	out := api.SitePage{Items: make([]api.Site, 0, len(page.Items)), Page: api.PageInfo{Limit: q.Limit, NextCursor: next}}
	for _, site := range page.Items {
		item, _ := apiSite(site)
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s *sitesOperations) createSite(r *http.Request, body api.SiteCreate) (api.Site, string, error) {
	in := inventory.NewSite{Slug: body.Slug, Name: body.Name, Address: body.Address}
	if body.Timezone != nil {
		in.Timezone = *body.Timezone
	}
	if body.Attributes != nil {
		raw, err := json.Marshal(*body.Attributes)
		if err != nil {
			return api.Site{}, "", field("#/body/attributes", "invalid", "must be a JSON object")
		}
		in.Attributes = raw
	}
	single := func(active int) error {
		if active > 0 {
			return errSecondSite
		}
		return nil
	}
	var site inventory.Site
	err := s.write(r.Context(), func(t inventory.Tx) (audit.Record, error) {
		var err error
		if site, err = inventory.CreateSiteIn(r.Context(), t, in, single); err != nil {
			return audit.Record{}, err
		}
		return siteEvent(r, "site.created", "site", site.ID, map[string]string{"slug": site.Slug, "name": site.Name})
	})
	if err != nil {
		return api.Site{}, "", err
	}
	out, etag := apiSite(site)
	return out, etag, nil
}

func (s *sitesOperations) getSite(r *http.Request, id openapi.UUID) (api.Site, string, error) {
	site, err := s.service.GetSite(r.Context(), id)
	if err != nil {
		return api.Site{}, "", sitesProblem(err)
	}
	out, etag := apiSite(site)
	return out, etag, nil
}

// changed names the members of a merge patch that are present.
func changed(members map[string]bool) []string {
	var out []string
	for _, name := range []string{"slug", "name", "timezone", "address", "attributes", "kind", "parent_id"} {
		if members[name] {
			out = append(out, name)
		}
	}
	return out
}

func (s *sitesOperations) updateSite(r *http.Request, id openapi.UUID, body api.SiteUpdate) (api.Site, string, error) {
	c := inventory.SiteChanges{Slug: body.Slug, Name: body.Name, Timezone: body.Timezone}
	if len(body.Address) > 0 {
		c.SetAddress = true
		if string(body.Address) != "null" {
			var address string
			if err := json.Unmarshal(body.Address, &address); err != nil {
				return api.Site{}, "", field("#/body/address", "type", "must be a string or null")
			}
			c.Address = &address
		}
	}
	if body.Attributes != nil {
		raw, err := json.Marshal(*body.Attributes)
		if err != nil {
			return api.Site{}, "", field("#/body/attributes", "invalid", "must be a JSON object")
		}
		c.Attributes = raw
	}
	fields := changed(map[string]bool{"slug": c.Slug != nil, "name": c.Name != nil, "timezone": c.Timezone != nil,
		"address": c.SetAddress, "attributes": c.Attributes != nil})
	var site inventory.Site
	err := s.write(r.Context(), func(t inventory.Tx) (audit.Record, error) {
		var err error
		site, err = inventory.UpdateSiteIn(r.Context(), t, id, c, func(current inventory.Site) error {
			return siteIfMatch(r, current.Version())
		})
		if err != nil {
			return audit.Record{}, err
		}
		return siteEvent(r, "site.updated", "site", site.ID, map[string]any{"fields": fields})
	})
	if err != nil {
		return api.Site{}, "", err
	}
	out, etag := apiSite(site)
	return out, etag, nil
}

func (s *sitesOperations) deleteSite(r *http.Request, id openapi.UUID) error {
	return s.write(r.Context(), func(t inventory.Tx) (audit.Record, error) {
		site, err := inventory.DeleteSiteIn(r.Context(), t, id, func(current inventory.Site) error {
			return siteIfMatch(r, current.Version())
		})
		if err != nil {
			return audit.Record{}, err
		}
		return siteEvent(r, "site.deleted", "site", site.ID, map[string]string{"slug": site.Slug, "name": site.Name})
	})
}

func (s *sitesOperations) listLocations(r *http.Request, params api.ListLocationsParams) (api.LocationPage, error) {
	var sort string
	if params.Sort != nil {
		sort = string(*params.Sort)
	}
	page, err := s.pageQuery(r, params.Q, sort)
	if err != nil {
		return api.LocationPage{}, err
	}
	q := inventory.LocationQuery{PageQuery: page, SiteID: params.SiteId, ParentID: params.ParentId}
	if params.Kind != nil {
		q.Kind = inventory.LocationKind(*params.Kind)
	}
	result, err := s.service.ListLocations(r.Context(), q)
	if err != nil {
		return api.LocationPage{}, sitesProblem(err)
	}
	next, err := s.next(r, result.Next)
	if err != nil {
		return api.LocationPage{}, err
	}
	out := api.LocationPage{Items: make([]api.Location, 0, len(result.Items)), Page: api.PageInfo{Limit: page.Limit, NextCursor: next}}
	for _, l := range result.Items {
		item, _ := apiLocation(l)
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func locationDetails(l inventory.Location) map[string]string {
	return map[string]string{"site_id": l.SiteID.String(), "name": l.Name, "kind": string(l.Kind)}
}

func (s *sitesOperations) createLocation(r *http.Request, body api.LocationCreate) (api.Location, string, error) {
	in := inventory.NewLocation{SiteID: body.SiteId, ParentID: body.ParentId, Name: body.Name, Kind: inventory.LocationKind(body.Kind)}
	var l inventory.Location
	err := s.write(r.Context(), func(t inventory.Tx) (audit.Record, error) {
		var err error
		if l, err = inventory.CreateLocationIn(r.Context(), t, in); err != nil {
			return audit.Record{}, err
		}
		return siteEvent(r, "location.created", "location", l.ID, locationDetails(l))
	})
	if err != nil {
		return api.Location{}, "", err
	}
	out, etag := apiLocation(l)
	return out, etag, nil
}

func (s *sitesOperations) getLocation(r *http.Request, id openapi.UUID) (api.Location, string, error) {
	l, err := s.service.GetLocation(r.Context(), id)
	if err != nil {
		return api.Location{}, "", sitesProblem(err)
	}
	out, etag := apiLocation(l)
	return out, etag, nil
}

func (s *sitesOperations) updateLocation(r *http.Request, id openapi.UUID, body api.LocationUpdate) (api.Location, string, error) {
	c := inventory.LocationChanges{Name: body.Name}
	if body.Kind != nil {
		kind := inventory.LocationKind(*body.Kind)
		c.Kind = &kind
	}
	if len(body.ParentId) > 0 {
		c.SetParent = true
		if string(body.ParentId) != "null" {
			var parent uuid.UUID
			if err := json.Unmarshal(body.ParentId, &parent); err != nil {
				return api.Location{}, "", field("#/body/parent_id", "type", "must be a location id or null")
			}
			c.ParentID = &parent
		}
	}
	fields := changed(map[string]bool{"name": c.Name != nil, "kind": c.Kind != nil, "parent_id": c.SetParent})
	var l inventory.Location
	err := s.write(r.Context(), func(t inventory.Tx) (audit.Record, error) {
		var err error
		l, err = inventory.UpdateLocationIn(r.Context(), t, id, c, func(current inventory.Location) error {
			return siteIfMatch(r, current.Version())
		})
		if err != nil {
			return audit.Record{}, err
		}
		return siteEvent(r, "location.updated", "location", l.ID, map[string]any{"fields": fields})
	})
	if err != nil {
		return api.Location{}, "", err
	}
	out, etag := apiLocation(l)
	return out, etag, nil
}

func (s *sitesOperations) deleteLocation(r *http.Request, id openapi.UUID) error {
	return s.write(r.Context(), func(t inventory.Tx) (audit.Record, error) {
		l, err := inventory.DeleteLocationIn(r.Context(), t, id, func(current inventory.Location) error {
			return siteIfMatch(r, current.Version())
		})
		if err != nil {
			return audit.Record{}, err
		}
		return siteEvent(r, "location.deleted", "location", l.ID, locationDetails(l))
	})
}
