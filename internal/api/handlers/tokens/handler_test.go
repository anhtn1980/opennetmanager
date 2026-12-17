package tokens

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/tokens"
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

func TestCreateAnswersOnceWithLocationAndNoStore(t *testing.T) {
	id := uuid.New()
	value := "onm_" + strings.Repeat("x", 43)
	h := handler(t)
	h.CreateOwn = func(_ *http.Request, body api.ApiTokenCreate) (api.ApiTokenCreated, error) {
		if body.Name != "ci" {
			t.Fatalf("body %+v", body)
		}
		return api.ApiTokenCreated{Id: &id, Name: "ci", Token: &value}, nil
	}
	w := httptest.NewRecorder()
	h.CreateOwnToken(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ci"}`)), api.CreateOwnTokenParams{})
	if w.Code != http.StatusCreated || w.Header().Get("Location") != "/api/v1/auth/tokens/"+id.String() ||
		w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), value) {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
	}
}

func TestMalformedBodyAndErrors(t *testing.T) {
	h := handler(t)
	h.CreateOwn = func(*http.Request, api.ApiTokenCreate) (api.ApiTokenCreated, error) {
		t.Fatal("operation reached")
		return api.ApiTokenCreated{}, nil
	}
	h.RevokeAny = func(*http.Request, openapi.UUID) error { return &httpx.Problem{Code: httpx.CodeNotFound} }
	h.ListOwn = func(*http.Request, api.ListOwnTokensParams) (api.ApiTokenPage, error) {
		return api.ApiTokenPage{}, errors.New("boom")
	}

	w := httptest.NewRecorder()
	h.CreateOwnToken(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{`)), api.CreateOwnTokenParams{})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("malformed %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.RevokeAnyToken(w, httptest.NewRequest(http.MethodDelete, "/", nil), uuid.New(), api.RevokeAnyTokenParams{})
	if w.Code != http.StatusNotFound {
		t.Fatalf("revoke %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ListOwnTokens(w, httptest.NewRequest(http.MethodGet, "/", nil), api.ListOwnTokensParams{})
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "boom") {
		t.Fatalf("list %d %s", w.Code, w.Body)
	}
}
