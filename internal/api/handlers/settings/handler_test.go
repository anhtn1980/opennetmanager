package settings

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/settings"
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

func TestUpdatePassesTheValueAsSent(t *testing.T) {
	h := handler(t)
	h.Update = func(_ *http.Request, key string, value json.RawMessage) (api.Setting, string, error) {
		if key != "a.b" || string(value) != `{"x": 1.50}` {
			t.Fatalf("got %s %s", key, value)
		}
		return api.Setting{Key: key}, `"v7"`, nil
	}
	w := httptest.NewRecorder()
	h.UpdateSetting(w, httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"value":{"x": 1.50}}`)), "a.b", api.UpdateSettingParams{})
	if w.Code != http.StatusOK || w.Header().Get("ETag") != `"v7"` || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
}

func TestUpdateWithoutValueIsInvalid(t *testing.T) {
	h := handler(t)
	h.Update = func(*http.Request, string, json.RawMessage) (api.Setting, string, error) {
		t.Fatal("operation reached")
		return api.Setting{}, "", nil
	}
	for _, body := range []string{`{`, `{}`} {
		w := httptest.NewRecorder()
		h.UpdateSetting(w, httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body)), "a.b", api.UpdateSettingParams{})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", body, w.Code)
		}
	}
}
