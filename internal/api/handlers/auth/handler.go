package auth

import (
	"encoding/json"
	"net/http"
	"time"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/auth"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// Operations binds the HTTP contract to the application services. Mutations
// return only after the store transaction and its audit event commit.
type Operations struct {
	Login         func(*http.Request, api.LoginRequest) (api.Me, string, *http.Cookie, error)
	Logout        func(*http.Request) (*http.Cookie, error)
	Me            func(*http.Request) (api.Me, string, error)
	UpdateMe      func(*http.Request, api.MeUpdate) (api.Me, string, error)
	Password      func(*http.Request, api.PasswordChangeRequest) (*http.Cookie, error)
	Sessions      func(*http.Request, api.ListOwnSessionsParams) (api.SessionPage, error)
	RevokeSession func(*http.Request, string) (*http.Cookie, error)
	StepUp        func(*http.Request, api.StepUpRequest) (time.Time, error)
}

type Handler struct {
	Operations
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

func decode[T any](h Handler, w http.ResponseWriter, r *http.Request) (T, bool) {
	var body T
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.Problems.Write(w, r, &httpx.Problem{Code: httpx.CodeInvalidRequest})
		return body, false
	}
	return body, true
}

func (h Handler) respond(w http.ResponseWriter, r *http.Request, status int, body any, etag string, cookie *http.Cookie, err error) {
	if err != nil {
		h.Problems.Fail(w, r, err)
		return
	}
	if etag != "" {
		httpx.SetETag(w.Header(), etag)
	}
	if cookie != nil {
		http.SetCookie(w, cookie)
	}
	if body == nil {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h Handler) Login(w http.ResponseWriter, r *http.Request) {
	body, ok := decode[api.LoginRequest](h, w, r)
	if !ok {
		return
	}
	me, etag, cookie, err := h.Operations.Login(r, body)
	h.respond(w, r, http.StatusOK, me, etag, cookie, err)
}

func (h Handler) Logout(w http.ResponseWriter, r *http.Request, _ api.LogoutParams) {
	cookie, err := h.Operations.Logout(r)
	h.respond(w, r, http.StatusNoContent, nil, "", cookie, err)
}

func (h Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	me, etag, err := h.Operations.Me(r)
	h.respond(w, r, http.StatusOK, me, etag, nil, err)
}

func (h Handler) UpdateMe(w http.ResponseWriter, r *http.Request, _ api.UpdateMeParams) {
	body, ok := decode[api.MeUpdate](h, w, r)
	if !ok {
		return
	}
	me, etag, err := h.Operations.UpdateMe(r, body)
	h.respond(w, r, http.StatusOK, me, etag, nil, err)
}

func (h Handler) ChangeOwnPassword(w http.ResponseWriter, r *http.Request, _ api.ChangeOwnPasswordParams) {
	body, ok := decode[api.PasswordChangeRequest](h, w, r)
	if !ok {
		return
	}
	cookie, err := h.Operations.Password(r, body)
	h.respond(w, r, http.StatusNoContent, nil, "", cookie, err)
}

func (h Handler) ListOwnSessions(w http.ResponseWriter, r *http.Request, params api.ListOwnSessionsParams) {
	page, err := h.Operations.Sessions(r, params)
	h.respond(w, r, http.StatusOK, page, "", nil, err)
}

func (h Handler) RevokeOwnSession(w http.ResponseWriter, r *http.Request, id string, _ api.RevokeOwnSessionParams) {
	cookie, err := h.Operations.RevokeSession(r, id)
	h.respond(w, r, http.StatusNoContent, nil, "", cookie, err)
}

func (h Handler) StepUp(w http.ResponseWriter, r *http.Request, _ api.StepUpParams) {
	body, ok := decode[api.StepUpRequest](h, w, r)
	if !ok {
		return
	}
	until, err := h.Operations.StepUp(r, body)
	h.respond(w, r, http.StatusOK, api.StepUpResult{StepUpUntil: until}, "", nil, err)
}
