// Package setup serves the first-run setup operations (CARD-M1-33, SEC-007):
// whether setup is still required, and the one-time creation of the first
// administrator. The composition root binds them to internal/auth/setup.
package setup

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/setup"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// Patterns are the only routes this package registers.
const (
	StatusPattern   = "GET /api/v1/setup"
	CompletePattern = "POST /api/v1/setup"
)

// Operations binds the HTTP contract to the application services.
type Operations struct {
	// Status reports only whether setup is still required.
	Status func(*http.Request) (api.SetupStatus, error)
	// Complete creates the first administrator and returns its principal and
	// the cookie of the session it was logged in with.
	Complete func(*http.Request, api.SetupRequest) (api.Me, *http.Cookie, error)
}

// Handler implements the generated setup interface.
type Handler struct {
	Operations
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

// GetSetupStatus answers whether setup is required, and nothing else.
func (h Handler) GetSetupStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.Status(r)
	h.respond(w, r, http.StatusOK, status, nil, err)
}

// CompleteSetup creates the first administrator. The body carries the setup
// token and the password; neither is ever written back (SEC-023).
func (h Handler) CompleteSetup(w http.ResponseWriter, r *http.Request) {
	var body api.SetupRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.Problems.BindError(w, r, err)
		return
	}
	me, cookie, err := h.Complete(r, body)
	h.respond(w, r, http.StatusCreated, me, cookie, err)
}

func (h Handler) respond(w http.ResponseWriter, r *http.Request, status int, body any, cookie *http.Cookie, err error) {
	// The answers depend on server state and a completion sets a session
	// cookie, so no cache may keep them.
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		setRetryAfter(w, err)
		h.Problems.Fail(w, r, err)
		return
	}
	if cookie != nil {
		http.SetCookie(w, cookie)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// RetryAfterMember is the problem member that carries the wait of a
// rate-limited answer (ProblemRateLimited.retry_after_seconds).
const RetryAfterMember = "retry_after_seconds"

// setRetryAfter copies the wait of a rate-limited problem into the Retry-After
// header, so clients that read only the header see it too.
func setRetryAfter(w http.ResponseWriter, err error) {
	var prob *httpx.Problem
	if !errors.As(err, &prob) || prob.Code != httpx.CodeRateLimited {
		return
	}
	if seconds, ok := prob.Extensions[RetryAfterMember].(int); ok && seconds >= 0 {
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
	}
}

// Mux is the part of the application mux that Mount uses.
type Mux interface {
	HandleFunc(string, func(http.ResponseWriter, *http.Request))
}

// Mount registers the two setup operations.
func Mount(mux Mux, h Handler) {
	wrapper := api.ServerInterfaceWrapper{Handler: h, ErrorHandlerFunc: h.Problems.BindError}
	mux.HandleFunc(StatusPattern, wrapper.GetSetupStatus)
	mux.HandleFunc(CompletePattern, wrapper.CompleteSetup)
}
