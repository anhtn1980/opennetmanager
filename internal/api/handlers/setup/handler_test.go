package setup

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/setup"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

type routes map[string]func(http.ResponseWriter, *http.Request)

func (m routes) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m[pattern] = h
}

func testHandler(t *testing.T, ops Operations) routes {
	t.Helper()
	problems, err := httpx.NewProblems(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	mux := routes{}
	Mount(mux, Handler{Operations: ops, Problems: problems})
	return mux
}

func TestMountRegistersOnlyTheSetupRoutes(t *testing.T) {
	mux := testHandler(t, Operations{})
	if len(mux) != 2 || mux[StatusPattern] == nil || mux[CompletePattern] == nil {
		t.Fatalf("routes = %v", mux)
	}
}

func TestStatusAnswersOnlyWhetherSetupIsRequired(t *testing.T) {
	mux := testHandler(t, Operations{Status: func(*http.Request) (api.SetupStatus, error) {
		return api.SetupStatus{SetupRequired: true}, nil
	}})
	w := httptest.NewRecorder()
	mux[StatusPattern](w, httptest.NewRequest(http.MethodGet, "/api/v1/setup", nil))
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d, headers %v", w.Code, w.Header())
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 1 || body["setup_required"] != true {
		t.Fatalf("body = %v", body)
	}
}

func TestCompleteReturnsThePrincipalAndCookie(t *testing.T) {
	var got api.SetupRequest
	mux := testHandler(t, Operations{Complete: func(_ *http.Request, body api.SetupRequest) (api.Me, *http.Cookie, error) {
		got = body
		return api.Me{AuthMethod: api.Session, User: api.User{Username: body.Admin.Username}}, &http.Cookie{Name: "c", Value: "v"}, nil
	}})
	token := strings.Repeat("t", 20)
	in := `{"setup_token":"` + token + `","admin":{"username":"first","display_name":"First","password":"` + strings.Repeat("p", 14) + `"}}`
	w := httptest.NewRecorder()
	mux[CompletePattern](w, httptest.NewRequest(http.MethodPost, "/api/v1/setup", strings.NewReader(in)))
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}
	if got.SetupToken == nil || *got.SetupToken != token || got.Admin.Username != "first" {
		t.Fatalf("decoded %+v", got)
	}
	if c := w.Result().Cookies(); len(c) != 1 || c[0].Value != "v" {
		t.Fatalf("cookies %v", c)
	}
	if strings.Contains(w.Body.String(), token) || strings.Contains(w.Body.String(), "ppppppppppppp") {
		t.Fatalf("response echoes a secret: %s", w.Body)
	}
}

func TestCompleteRefusesABodyThatIsNotJSON(t *testing.T) {
	called := false
	mux := testHandler(t, Operations{Complete: func(*http.Request, api.SetupRequest) (api.Me, *http.Cookie, error) {
		called = true
		return api.Me{}, nil, nil
	}})
	w := httptest.NewRecorder()
	mux[CompletePattern](w, httptest.NewRequest(http.MethodPost, "/api/v1/setup", strings.NewReader("{")))
	if w.Code != http.StatusBadRequest || called {
		t.Fatalf("status %d, called %t", w.Code, called)
	}
}

func TestProblemsKeepTheirCodeAndRateLimitSetsRetryAfter(t *testing.T) {
	for _, tc := range []struct {
		err        error
		status     int
		code       string
		retryAfter string
	}{
		{&httpx.Problem{Code: httpx.CodeSetupTokenInvalid}, 403, "setup-token-invalid", ""},
		{&httpx.Problem{Code: httpx.CodeSetupCompleted}, 410, "setup-completed", ""},
		{errors.Join(&httpx.Problem{Code: httpx.CodeRateLimited, Extensions: map[string]any{RetryAfterMember: 3}}), 429, "rate-limited", "3"},
		{errors.New("database is down"), 500, "internal-error", ""},
	} {
		mux := testHandler(t, Operations{Complete: func(*http.Request, api.SetupRequest) (api.Me, *http.Cookie, error) {
			return api.Me{}, nil, tc.err
		}})
		w := httptest.NewRecorder()
		mux[CompletePattern](w, httptest.NewRequest(http.MethodPost, "/api/v1/setup", strings.NewReader(`{"admin":{}}`)))
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if w.Code != tc.status || body["code"] != tc.code || w.Header().Get("Retry-After") != tc.retryAfter {
			t.Errorf("%v: status %d, body %v, Retry-After %q", tc.err, w.Code, body, w.Header().Get("Retry-After"))
		}
		if tc.retryAfter != "" && body[RetryAfterMember] != float64(3) {
			t.Errorf("retry_after_seconds = %v", body[RetryAfterMember])
		}
		if strings.Contains(w.Body.String(), "database") {
			t.Errorf("internal error text leaked: %s", w.Body)
		}
	}
}
