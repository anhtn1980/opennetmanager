// Package jobs binds the jobs contract (SPEC-005 §4.4) to the application:
// job definitions, their runs and the cancellation of a run (SEC-033).
package jobs

import (
	"encoding/json"
	"net/http"

	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/jobs"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// Operations binds the HTTP contract to the scheduler. Cancel returns only
// after the request and its audit record commit.
type Operations struct {
	ListJobs func(*http.Request, api.ListJobsParams) (api.JobPage, error)
	GetJob   func(*http.Request, openapi.UUID) (api.Job, error)
	ListRuns func(*http.Request, api.ListJobRunsParams) (api.JobRunPage, error)
	GetRun   func(*http.Request, openapi.UUID) (api.JobRun, error)
	Cancel   func(*http.Request, openapi.UUID) (api.JobRun, error)
}

// Handler implements the generated server interface.
type Handler struct {
	Operations
	Problems *httpx.Problems
}

var _ api.ServerInterface = Handler{}

func (h Handler) respond(w http.ResponseWriter, r *http.Request, status int, body any, err error) {
	if err != nil {
		h.Problems.Fail(w, r, err)
		return
	}
	// Runs change from one second to the next; no cache keeps them.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h Handler) ListJobs(w http.ResponseWriter, r *http.Request, params api.ListJobsParams) {
	page, err := h.Operations.ListJobs(r, params)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h Handler) GetJob(w http.ResponseWriter, r *http.Request, id openapi.UUID) {
	job, err := h.Operations.GetJob(r, id)
	h.respond(w, r, http.StatusOK, job, err)
}

func (h Handler) ListJobRuns(w http.ResponseWriter, r *http.Request, params api.ListJobRunsParams) {
	page, err := h.ListRuns(r, params)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h Handler) GetJobRun(w http.ResponseWriter, r *http.Request, id openapi.UUID) {
	run, err := h.GetRun(r, id)
	h.respond(w, r, http.StatusOK, run, err)
}

// CancelJobRun answers 202: a running run stops at its worker's next
// heartbeat, a queued one is cancelled at once.
func (h Handler) CancelJobRun(w http.ResponseWriter, r *http.Request, id openapi.UUID, _ api.CancelJobRunParams) {
	run, err := h.Cancel(r, id)
	h.respond(w, r, http.StatusAccepted, run, err)
}
