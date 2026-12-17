package sites

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/sites"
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

func TestCreateSetsLocationAndETag(t *testing.T) {
	id := uuid.New()
	h := handler(t)
	h.Operations.CreateLocation = func(_ *http.Request, body api.LocationCreate) (api.Location, string, error) {
		if body.Name != "HQ" {
			t.Fatalf("body %+v", body)
		}
		return api.Location{Id: &id, Name: "HQ"}, `"v7"`, nil
	}
	w := httptest.NewRecorder()
	h.CreateLocation(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"HQ","kind":"building","site_id":"`+id.String()+`"}`)),
		api.CreateLocationParams{})
	if w.Code != http.StatusCreated || w.Header().Get("Location") != "/api/v1/locations/"+id.String() || w.Header().Get("ETag") != `"v7"` ||
		w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
	}
}

func TestMalformedBodyNeverReachesTheOperation(t *testing.T) {
	h := handler(t)
	h.Operations.UpdateSite = func(*http.Request, openapi.UUID, api.SiteUpdate) (api.Site, string, error) {
		t.Fatal("operation reached")
		return api.Site{}, "", nil
	}
	w := httptest.NewRecorder()
	h.UpdateSite(w, httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{`)), uuid.New(), api.UpdateSiteParams{})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("malformed %d", w.Code)
	}
}

func TestDeleteAnswersNoContentOrProblem(t *testing.T) {
	h := handler(t)
	h.Operations.DeleteSite = func(*http.Request, openapi.UUID) error { return &httpx.Problem{Code: httpx.CodePreconditionFailed} }
	h.Operations.DeleteLocation = func(*http.Request, openapi.UUID) error { return nil }
	w := httptest.NewRecorder()
	h.DeleteSite(w, httptest.NewRequest(http.MethodDelete, "/", nil), uuid.New(), api.DeleteSiteParams{})
	if w.Code != http.StatusPreconditionFailed {
		t.Fatalf("site %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.DeleteLocation(w, httptest.NewRequest(http.MethodDelete, "/", nil), uuid.New(), api.DeleteLocationParams{})
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("location %d %s", w.Code, w.Body)
	}
}
