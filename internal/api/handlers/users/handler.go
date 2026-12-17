// Package users binds the users contract (SPEC-005 §4.4) to the application:
// the role catalogue, user administration, role assignments, password resets
// and the sessions of a user.
package users

import (
	"encoding/json"
	"net/http"

	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/users"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// Operations binds the HTTP contract to the application services. Mutations
// return only after the store transaction and its audit record commit.
type Operations struct {
	Roles          func(*http.Request) (api.RoleList, error)
	List           func(*http.Request, api.ListUsersParams) (api.UserPage, error)
	Create         func(*http.Request, api.UserCreate) (api.User, string, error)
	Get            func(*http.Request, openapi.UUID) (api.User, string, error)
	Update         func(*http.Request, openapi.UUID, api.UserUpdate) (api.User, string, error)
	Delete         func(*http.Request, openapi.UUID) error
	ReplaceRoles   func(*http.Request, openapi.UUID, api.RoleAssignmentsReplace) (api.User, string, *http.Cookie, error)
	ResetPassword  func(*http.Request, openapi.UUID, api.PasswordResetRequest) (*http.Cookie, error)
	Sessions       func(*http.Request, openapi.UUID, api.ListUserSessionsParams) (api.SessionPage, error)
	RevokeSessions func(*http.Request, openapi.UUID) (*http.Cookie, error)
}

// Handler implements the generated server interface.
type Handler struct {
	Operations
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

// response is what an operation answers with.
type response struct {
	status   int
	body     any
	etag     string
	location string
	cookie   *http.Cookie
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
	// Answers describe accounts and sessions; no cache keeps them.
	w.Header().Set("Cache-Control", "no-store")
	if out.etag != "" {
		httpx.SetETag(w.Header(), out.etag)
	}
	if out.location != "" {
		w.Header().Set("Location", out.location)
	}
	if out.cookie != nil {
		http.SetCookie(w, out.cookie)
	}
	if out.body == nil {
		w.WriteHeader(out.status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(out.status)
	_ = json.NewEncoder(w).Encode(out.body)
}

func (h Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.Roles(r)
	h.respond(w, r, response{status: http.StatusOK, body: roles}, err)
}

func (h Handler) ListUsers(w http.ResponseWriter, r *http.Request, params api.ListUsersParams) {
	page, err := h.List(r, params)
	h.respond(w, r, response{status: http.StatusOK, body: page}, err)
}

func (h Handler) CreateUser(w http.ResponseWriter, r *http.Request, _ api.CreateUserParams) {
	body, ok := decode[api.UserCreate](h, w, r)
	if !ok {
		return
	}
	user, etag, err := h.Create(r, body)
	out := response{status: http.StatusCreated, body: user, etag: etag}
	if err == nil && user.Id != nil {
		out.location = "/api/v1/users/" + user.Id.String()
	}
	h.respond(w, r, out, err)
}

func (h Handler) GetUser(w http.ResponseWriter, r *http.Request, id openapi.UUID) {
	user, etag, err := h.Get(r, id)
	h.respond(w, r, response{status: http.StatusOK, body: user, etag: etag}, err)
}

func (h Handler) UpdateUser(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.UpdateUserParams) {
	body, ok := decode[api.UserUpdate](h, w, r)
	if !ok {
		return
	}
	user, etag, err := h.Update(r, id, body)
	h.respond(w, r, response{status: http.StatusOK, body: user, etag: etag}, err)
}

func (h Handler) DeleteUser(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.DeleteUserParams) {
	err := h.Delete(r, id)
	h.respond(w, r, response{status: http.StatusNoContent}, err)
}

func (h Handler) ReplaceUserRoles(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.ReplaceUserRolesParams) {
	body, ok := decode[api.RoleAssignmentsReplace](h, w, r)
	if !ok {
		return
	}
	user, etag, cookie, err := h.ReplaceRoles(r, id, body)
	h.respond(w, r, response{status: http.StatusOK, body: user, etag: etag, cookie: cookie}, err)
}

func (h Handler) ResetUserPassword(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.ResetUserPasswordParams) {
	body, ok := decode[api.PasswordResetRequest](h, w, r)
	if !ok {
		return
	}
	cookie, err := h.ResetPassword(r, id, body)
	h.respond(w, r, response{status: http.StatusNoContent, cookie: cookie}, err)
}

func (h Handler) ListUserSessions(w http.ResponseWriter, r *http.Request, id openapi.UUID, params api.ListUserSessionsParams) {
	page, err := h.Sessions(r, id, params)
	h.respond(w, r, response{status: http.StatusOK, body: page}, err)
}

func (h Handler) RevokeUserSessions(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.RevokeUserSessionsParams) {
	cookie, err := h.RevokeSessions(r, id)
	h.respond(w, r, response{status: http.StatusNoContent, cookie: cookie}, err)
}
