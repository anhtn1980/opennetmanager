// Package tokens binds the API token contract (SPEC-005 §4.4) to the
// application: a user's own tokens and the administrators' view of all of them.
package tokens

import (
	"encoding/json"
	"net/http"

	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/tokens"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// Operations binds the HTTP contract to the application services. Create is
// the only operation that returns the token value, once (SEC-006).
type Operations struct {
	ListOwn   func(*http.Request, api.ListOwnTokensParams) (api.ApiTokenPage, error)
	CreateOwn func(*http.Request, api.ApiTokenCreate) (api.ApiTokenCreated, error)
	RevokeOwn func(*http.Request, openapi.UUID) error
	ListAll   func(*http.Request, api.ListAllTokensParams) (api.ApiTokenPage, error)
	RevokeAny func(*http.Request, openapi.UUID) error
}

// Handler implements the generated server interface.
type Handler struct {
	Operations
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

func (h Handler) respond(w http.ResponseWriter, r *http.Request, status int, body any, location string, err error) {
	if err != nil {
		h.Problems.Fail(w, r, err)
		return
	}
	// A created token is a secret, and lists describe credentials: no cache
	// keeps either.
	w.Header().Set("Cache-Control", "no-store")
	if location != "" {
		w.Header().Set("Location", location)
	}
	if body == nil {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h Handler) ListOwnTokens(w http.ResponseWriter, r *http.Request, params api.ListOwnTokensParams) {
	page, err := h.ListOwn(r, params)
	h.respond(w, r, http.StatusOK, page, "", err)
}

func (h Handler) CreateOwnToken(w http.ResponseWriter, r *http.Request, _ api.CreateOwnTokenParams) {
	var body api.ApiTokenCreate
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.Problems.Write(w, r, &httpx.Problem{Code: httpx.CodeInvalidRequest})
		return
	}
	created, err := h.CreateOwn(r, body)
	location := ""
	if err == nil && created.Id != nil {
		location = "/api/v1/auth/tokens/" + created.Id.String()
	}
	h.respond(w, r, http.StatusCreated, created, location, err)
}

func (h Handler) RevokeOwnToken(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.RevokeOwnTokenParams) {
	h.respond(w, r, http.StatusNoContent, nil, "", h.RevokeOwn(r, id))
}

func (h Handler) ListAllTokens(w http.ResponseWriter, r *http.Request, params api.ListAllTokensParams) {
	page, err := h.ListAll(r, params)
	h.respond(w, r, http.StatusOK, page, "", err)
}

func (h Handler) RevokeAnyToken(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.RevokeAnyTokenParams) {
	h.respond(w, r, http.StatusNoContent, nil, "", h.RevokeAny(r, id))
}
