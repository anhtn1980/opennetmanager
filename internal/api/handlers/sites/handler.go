// Package sites binds the sites contract (SPEC-005 §4.4) to the application:
// sites and their location trees, with entity tags on every read and write
// (D12).
package sites

import (
	"encoding/json"
	"net/http"

	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/sites"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// Operations binds the HTTP contract to the inventory services. Reads and
// writes of one entity return its entity tag. Updates and deletes must check
// If-Match against the current version themselves, inside the transaction
// that writes, because the request validator does not compare versions.
type Operations struct {
	ListSites  func(*http.Request, api.ListSitesParams) (api.SitePage, error)
	CreateSite func(*http.Request, api.SiteCreate) (api.Site, string, error)
	GetSite    func(*http.Request, openapi.UUID) (api.Site, string, error)
	UpdateSite func(*http.Request, openapi.UUID, api.SiteUpdate) (api.Site, string, error)
	DeleteSite func(*http.Request, openapi.UUID) error

	ListLocations  func(*http.Request, api.ListLocationsParams) (api.LocationPage, error)
	CreateLocation func(*http.Request, api.LocationCreate) (api.Location, string, error)
	GetLocation    func(*http.Request, openapi.UUID) (api.Location, string, error)
	UpdateLocation func(*http.Request, openapi.UUID, api.LocationUpdate) (api.Location, string, error)
	DeleteLocation func(*http.Request, openapi.UUID) error
}

// Handler implements the generated server interface.
type Handler struct {
	Operations
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

type response struct {
	status         int
	body           any
	etag, location string
}

func decode[T any](h Handler, w http.ResponseWriter, r *http.Request) (T, bool) {
	var body T
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.Problems.Write(w, r, &httpx.Problem{Code: httpx.CodeInvalidRequest})
		return body, false
	}
	return body, true
}

func (h Handler) respond(w http.ResponseWriter, r *http.Request, out response, err error) {
	if err != nil {
		h.Problems.Fail(w, r, err)
		return
	}
	// As every other answer of the API: no cache keeps it.
	w.Header().Set("Cache-Control", "no-store")
	if out.etag != "" {
		httpx.SetETag(w.Header(), out.etag)
	}
	if out.location != "" {
		w.Header().Set("Location", out.location)
	}
	if out.body == nil {
		w.WriteHeader(out.status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(out.status)
	_ = json.NewEncoder(w).Encode(out.body)
}

func created(path string, id *openapi.UUID) string {
	if id == nil {
		return ""
	}
	return path + id.String()
}

func (h Handler) ListSites(w http.ResponseWriter, r *http.Request, params api.ListSitesParams) {
	page, err := h.Operations.ListSites(r, params)
	h.respond(w, r, response{status: http.StatusOK, body: page}, err)
}

func (h Handler) CreateSite(w http.ResponseWriter, r *http.Request, _ api.CreateSiteParams) {
	body, ok := decode[api.SiteCreate](h, w, r)
	if !ok {
		return
	}
	site, etag, err := h.Operations.CreateSite(r, body)
	h.respond(w, r, response{status: http.StatusCreated, body: site, etag: etag, location: created("/api/v1/sites/", site.Id)}, err)
}

func (h Handler) GetSite(w http.ResponseWriter, r *http.Request, id openapi.UUID) {
	site, etag, err := h.Operations.GetSite(r, id)
	h.respond(w, r, response{status: http.StatusOK, body: site, etag: etag}, err)
}

func (h Handler) UpdateSite(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.UpdateSiteParams) {
	body, ok := decode[api.SiteUpdate](h, w, r)
	if !ok {
		return
	}
	site, etag, err := h.Operations.UpdateSite(r, id, body)
	h.respond(w, r, response{status: http.StatusOK, body: site, etag: etag}, err)
}

func (h Handler) DeleteSite(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.DeleteSiteParams) {
	h.respond(w, r, response{status: http.StatusNoContent}, h.Operations.DeleteSite(r, id))
}

func (h Handler) ListLocations(w http.ResponseWriter, r *http.Request, params api.ListLocationsParams) {
	page, err := h.Operations.ListLocations(r, params)
	h.respond(w, r, response{status: http.StatusOK, body: page}, err)
}

func (h Handler) CreateLocation(w http.ResponseWriter, r *http.Request, _ api.CreateLocationParams) {
	body, ok := decode[api.LocationCreate](h, w, r)
	if !ok {
		return
	}
	l, etag, err := h.Operations.CreateLocation(r, body)
	h.respond(w, r, response{status: http.StatusCreated, body: l, etag: etag, location: created("/api/v1/locations/", l.Id)}, err)
}

func (h Handler) GetLocation(w http.ResponseWriter, r *http.Request, id openapi.UUID) {
	l, etag, err := h.Operations.GetLocation(r, id)
	h.respond(w, r, response{status: http.StatusOK, body: l, etag: etag}, err)
}

func (h Handler) UpdateLocation(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.UpdateLocationParams) {
	body, ok := decode[api.LocationUpdate](h, w, r)
	if !ok {
		return
	}
	l, etag, err := h.Operations.UpdateLocation(r, id, body)
	h.respond(w, r, response{status: http.StatusOK, body: l, etag: etag}, err)
}

func (h Handler) DeleteLocation(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.DeleteLocationParams) {
	h.respond(w, r, response{status: http.StatusNoContent}, h.Operations.DeleteLocation(r, id))
}
