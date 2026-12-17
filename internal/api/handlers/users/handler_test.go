package users

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/users"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

func handler(t *testing.T) Handler {
	t.Helper()
	p, err := httpx.NewProblems(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return Handler{Problems: p}
}

func TestCreateSetsLocationETagAndNoStore(t *testing.T) {
	id := uuid.New()
	h := handler(t)
	h.Create = func(_ *http.Request, body api.UserCreate) (api.User, string, error) {
		if body.Username != "alice" {
			t.Fatalf("body %+v", body)
		}
		return api.User{Id: &id, Username: "alice"}, `"7"`, nil
	}
	w := httptest.NewRecorder()
	h.CreateUser(w, httptest.NewRequest(http.MethodPost, "/api/v1/users", strings.NewReader(`{"username":"alice"}`)), api.CreateUserParams{})
	if w.Code != http.StatusCreated || w.Header().Get("Location") != "/api/v1/users/"+id.String() ||
		w.Header().Get("ETag") != `"7"` || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
	}
}

func TestMalformedBodyIsInvalidRequest(t *testing.T) {
	h := handler(t)
	h.ResetPassword = func(*http.Request, openapi.UUID, api.PasswordResetRequest) (*http.Cookie, error) {
		t.Fatal("operation reached")
		return nil, nil
	}
	w := httptest.NewRecorder()
	h.ResetUserPassword(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{`)), uuid.New(), api.ResetUserPasswordParams{})
	if w.Code != http.StatusBadRequest || !bytes.Contains(w.Body.Bytes(), []byte("invalid-request")) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestErrorsBecomeProblemsAndCookiesAreSet(t *testing.T) {
	h := handler(t)
	h.Delete = func(*http.Request, openapi.UUID) error {
		return &httpx.Problem{Code: httpx.CodeConflict}
	}
	h.RevokeSessions = func(*http.Request, openapi.UUID) (*http.Cookie, error) {
		return &http.Cookie{Name: "__Host-onm_session", MaxAge: -1}, nil
	}
	h.Get = func(*http.Request, openapi.UUID) (api.User, string, error) {
		return api.User{}, "", errors.New("boom")
	}
	w := httptest.NewRecorder()
	h.DeleteUser(w, httptest.NewRequest(http.MethodDelete, "/", nil), uuid.New(), api.DeleteUserParams{})
	if w.Code != http.StatusConflict {
		t.Fatalf("delete %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	h.RevokeUserSessions(w, httptest.NewRequest(http.MethodDelete, "/", nil), uuid.New(), api.RevokeUserSessionsParams{})
	if w.Code != http.StatusNoContent || !strings.Contains(w.Header().Get("Set-Cookie"), "__Host-onm_session=") || w.Body.Len() != 0 {
		t.Fatalf("revoke %d %v", w.Code, w.Header())
	}
	w = httptest.NewRecorder()
	h.GetUser(w, httptest.NewRequest(http.MethodGet, "/", nil), uuid.New())
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "boom") {
		t.Fatalf("get %d %s", w.Code, w.Body)
	}
}
