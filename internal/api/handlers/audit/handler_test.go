package audit

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/audit"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

func TestAnswersAndProblems(t *testing.T) {
	p, err := httpx.NewProblems(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h := Handler{Problems: p, Operations: Operations{
		List: func(*http.Request, api.ListAuditRecordsParams) (api.AuditRecordPage, error) {
			return api.AuditRecordPage{Items: []api.AuditRecord{}}, nil
		},
		Get: func(*http.Request, openapi.UUID) (api.AuditRecord, error) {
			return api.AuditRecord{}, &httpx.Problem{Code: httpx.CodeNotFound}
		},
	}}
	w := httptest.NewRecorder()
	h.ListAuditRecords(w, httptest.NewRequest(http.MethodGet, "/", nil), api.ListAuditRecordsParams{})
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatalf("list %d %v %s", w.Code, w.Header(), w.Body)
	}
	w = httptest.NewRecorder()
	h.GetAuditRecord(w, httptest.NewRequest(http.MethodGet, "/", nil), uuid.New())
	if w.Code != http.StatusNotFound {
		t.Fatalf("get %d", w.Code)
	}
}
