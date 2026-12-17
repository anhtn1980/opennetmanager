package auth

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/auth"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

func testHandler(t *testing.T, ops Operations) Handler {
	t.Helper()
	problems, err := httpx.NewProblems(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return Handler{Operations: ops, Problems: problems}
}

func code(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("body %q: %v", w.Body, err)
	}
	return p.Code
}

func TestMalformedBodyNeverReachesOperation(t *testing.T) {
	called := false
	h := testHandler(t, Operations{
		Login: func(*http.Request, api.LoginRequest) (api.Me, string, *http.Cookie, error) {
			called = true
			return api.Me{}, "", nil, nil
		},
		StepUp: func(*http.Request, api.StepUpRequest) (time.Time, error) { called = true; return time.Time{}, nil },
		Password: func(*http.Request, api.PasswordChangeRequest) (*http.Cookie, error) {
			called = true
			return nil, nil
		},
		UpdateMe: func(*http.Request, api.MeUpdate) (api.Me, string, error) { called = true; return api.Me{}, "", nil },
	})
	for name, serve := range map[string]func(http.ResponseWriter, *http.Request){
		"login":    h.Login,
		"step-up":  func(w http.ResponseWriter, r *http.Request) { h.StepUp(w, r, api.StepUpParams{}) },
		"password": func(w http.ResponseWriter, r *http.Request) { h.ChangeOwnPassword(w, r, api.ChangeOwnPasswordParams{}) },
		"me":       func(w http.ResponseWriter, r *http.Request) { h.UpdateMe(w, r, api.UpdateMeParams{}) },
	} {
		w := httptest.NewRecorder()
		serve(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"password":`)))
		if w.Code != http.StatusBadRequest || code(t, w) != string(httpx.CodeInvalidRequest) || called {
			t.Fatalf("%s: status %d, body %s, called %t", name, w.Code, w.Body, called)
		}
	}
}

func TestResponsesCarryCookieETagAndProblem(t *testing.T) {
	cookie := &http.Cookie{Name: "__Host-onm_session", Value: "v", Path: "/", Secure: true, HttpOnly: true}
	h := testHandler(t, Operations{
		Login: func(*http.Request, api.LoginRequest) (api.Me, string, *http.Cookie, error) {
			return api.Me{AuthMethod: api.MeAuthMethodSession}, "\"7\"", cookie, nil
		},
		Logout: func(*http.Request) (*http.Cookie, error) {
			return nil, &httpx.Problem{Code: httpx.CodeUnauthenticated}
		},
		Me: func(*http.Request) (api.Me, string, error) { return api.Me{}, "", errors.New("database down") },
	})
	w := httptest.NewRecorder()
	h.Login(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"username":"a","password":"b"}`)))
	if w.Code != http.StatusOK || w.Header().Get("ETag") != "\"7\"" || len(w.Result().Cookies()) != 1 {
		t.Fatalf("login: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "application/json") || !strings.Contains(w.Body.String(), `"auth_method":"session"`) {
		t.Fatalf("login body: %s", w.Body)
	}
	w = httptest.NewRecorder()
	h.Logout(w, httptest.NewRequest(http.MethodPost, "/", nil), api.LogoutParams{})
	if w.Code != http.StatusUnauthorized || code(t, w) != string(httpx.CodeUnauthenticated) || len(w.Result().Cookies()) != 0 {
		t.Fatalf("logout: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	h.GetMe(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "database down") {
		t.Fatalf("internal error leaked: %d %s", w.Code, w.Body)
	}
}
