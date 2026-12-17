package jobs

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/jobs"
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

func TestCancelAnswersAccepted(t *testing.T) {
	id := uuid.New()
	h := handler(t)
	h.Cancel = func(_ *http.Request, got openapi.UUID) (api.JobRun, error) {
		return api.JobRun{Id: got, Status: "running", CancelRequested: true}, nil
	}
	w := httptest.NewRecorder()
	h.CancelJobRun(w, httptest.NewRequest(http.MethodPost, "/", nil), id, api.CancelJobRunParams{})
	if w.Code != http.StatusAccepted || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
	}
}

func TestErrorsBecomeProblems(t *testing.T) {
	h := handler(t)
	h.Cancel = func(*http.Request, openapi.UUID) (api.JobRun, error) {
		return api.JobRun{}, &httpx.Problem{Code: httpx.CodeJobNotCancellable}
	}
	h.Operations.ListJobs = func(*http.Request, api.ListJobsParams) (api.JobPage, error) { return api.JobPage{}, errors.New("boom") }
	w := httptest.NewRecorder()
	h.CancelJobRun(w, httptest.NewRequest(http.MethodPost, "/", nil), uuid.New(), api.CancelJobRunParams{})
	if w.Code != http.StatusConflict {
		t.Fatalf("not cancellable %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	h.ListJobs(w, httptest.NewRequest(http.MethodGet, "/", nil), api.ListJobsParams{})
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("internal %d %s", w.Code, w.Body)
	}
}
