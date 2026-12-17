package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/jobs"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/jobs"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/scheduler"
	"github.com/anhtn1980/opennetmanager/internal/scheduler/store"
)

func init() { RegisterHandlers("jobs", mountJobs) }

type jobsOperations struct {
	db     *store.Store
	audit  *audit.Writer
	cursor *httpx.CursorCodec
}

func mountJobs(mux Mux, d Deps) {
	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		panic(err)
	}
	j := &jobsOperations{db: store.New(d.App), audit: d.Audit, cursor: httpx.NewRandomCursorCodec()}
	api.HandlerWithOptions(handler.Handler{Problems: problems, Operations: handler.Operations{
		ListJobs: j.listJobs, GetJob: j.getJob, ListRuns: j.listRuns, GetRun: j.getRun, Cancel: j.cancel,
	}}, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: problems.BindError})
}

// jobsProblem maps the scheduler's errors to the contract.
func jobsProblem(err error) error {
	switch {
	case errors.Is(err, scheduler.ErrNotFound), errors.Is(err, scheduler.ErrJobNotFound):
		return &httpx.Problem{Code: httpx.CodeNotFound}
	case errors.Is(err, scheduler.ErrFinished):
		return &httpx.Problem{Code: httpx.CodeJobNotCancellable}
	}
	return err
}

// sortParam splits a sort parameter into its key and direction.
func sortParam(s string) (key string, desc bool) {
	return strings.TrimPrefix(s, "-"), strings.HasPrefix(s, "-")
}

// listCursor decodes the cursor of the request, if any.
func (j *jobsOperations) listCursor(r *http.Request) (*scheduler.Cursor, error) {
	raw := r.URL.Query().Get("cursor")
	if raw == "" {
		return nil, nil
	}
	var c scheduler.Cursor
	if err := j.cursor.Decode(httpx.CursorScope(r), raw, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// nextCursor trims a list of limit+1 rows to limit and returns the cursor of
// the page that follows, if any.
func nextCursor[T any](j *jobsOperations, r *http.Request, rows []T, keys []string, limit int, id func(T) openapi.UUID) ([]T, *string, error) {
	if len(rows) <= limit {
		return rows, nil, nil
	}
	next, err := j.cursor.Encode(httpx.CursorScope(r), scheduler.Cursor{Value: keys[limit-1], ID: id(rows[limit-1])})
	if err != nil {
		return nil, nil, err
	}
	return rows[:limit], &next, nil
}

func kinds(in *[]api.JobKind) []scheduler.Kind {
	if in == nil {
		return nil
	}
	out := make([]scheduler.Kind, 0, len(*in))
	for _, k := range *in {
		out = append(out, scheduler.Kind(k))
	}
	return out
}

func (j *jobsOperations) listJobs(r *http.Request, params api.ListJobsParams) (api.JobPage, error) {
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return api.JobPage{}, err
	}
	after, err := j.listCursor(r)
	if err != nil {
		return api.JobPage{}, err
	}
	q := scheduler.JobQuery{SiteID: params.SiteId, Kinds: kinds(params.Kind), Enabled: params.Enabled, After: after, Limit: limit + 1}
	if params.Sort != nil {
		q.Sort, q.Desc = sortParam(string(*params.Sort))
	}
	rows, keys, err := j.db.ListJobs(r.Context(), q)
	if err != nil {
		return api.JobPage{}, err
	}
	rows, next, err := nextCursor(j, r, rows, keys, limit, func(x scheduler.Job) openapi.UUID { return x.ID })
	if err != nil {
		return api.JobPage{}, err
	}
	out := api.JobPage{Items: make([]api.Job, 0, len(rows)), Page: api.PageInfo{Limit: limit, NextCursor: next}}
	for _, row := range rows {
		out.Items = append(out.Items, apiJob(row))
	}
	return out, nil
}

func (j *jobsOperations) getJob(r *http.Request, id openapi.UUID) (api.Job, error) {
	row, err := j.db.GetJob(r.Context(), id)
	if err != nil {
		return api.Job{}, jobsProblem(err)
	}
	return apiJob(row), nil
}

func (j *jobsOperations) listRuns(r *http.Request, params api.ListJobRunsParams) (api.JobRunPage, error) {
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return api.JobRunPage{}, err
	}
	after, err := j.listCursor(r)
	if err != nil {
		return api.JobRunPage{}, err
	}
	q := scheduler.RunQuery{SiteID: params.SiteId, JobID: params.JobId, Kinds: kinds(params.Kind),
		Since: params.Since, Until: params.Until, After: after, Limit: limit + 1, Desc: true}
	if params.Status != nil {
		for _, s := range *params.Status {
			q.Statuses = append(q.Statuses, scheduler.Status(s))
		}
	}
	if params.Sort != nil {
		q.Sort, q.Desc = sortParam(string(*params.Sort))
	}
	if q.Since != nil && q.Until != nil && !q.Since.Before(*q.Until) {
		return api.JobRunPage{}, &httpx.Problem{Code: httpx.CodeValidationFailed,
			Errors: []httpx.FieldError{{Pointer: "#/query/since", Code: "range", Message: "must be before until"}}}
	}
	rows, keys, err := j.db.ListRuns(r.Context(), q)
	if err != nil {
		return api.JobRunPage{}, err
	}
	rows, next, err := nextCursor(j, r, rows, keys, limit, func(x scheduler.Run) openapi.UUID { return x.ID })
	if err != nil {
		return api.JobRunPage{}, err
	}
	out := api.JobRunPage{Items: make([]api.JobRun, 0, len(rows)), Page: api.PageInfo{Limit: limit, NextCursor: next}}
	for _, row := range rows {
		out.Items = append(out.Items, apiJobRun(row))
	}
	return out, nil
}

func (j *jobsOperations) getRun(r *http.Request, id openapi.UUID) (api.JobRun, error) {
	row, err := j.db.Get(r.Context(), id)
	if err != nil {
		return api.JobRun{}, jobsProblem(err)
	}
	return apiJobRun(row), nil
}

// cancel asks the run to stop and records job.cancelled in the same
// transaction (SEC-033, SEC-040). A run that has already ended answers
// job-not-cancellable and records nothing.
func (j *jobsOperations) cancel(r *http.Request, id openapi.UUID) (api.JobRun, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return api.JobRun{}, err
	}
	ctx := r.Context()
	err = j.db.InTx(ctx, func(tx pgx.Tx) error {
		status, err := j.db.RequestCancelTx(ctx, tx, id)
		if err != nil {
			return err
		}
		record := authEvent(r, p.UserID, "job.cancelled", "success")
		record.TargetType, record.TargetID = "job_run", &id
		record.Details, err = json.Marshal(map[string]string{"status": string(status)})
		if err != nil {
			return err
		}
		return j.audit.WriteTx(ctx, tx, record)
	})
	if err != nil {
		return api.JobRun{}, jobsProblem(err)
	}
	return j.getRun(r, id)
}

// apiJob is the public description of a job definition. Its parameters and
// target selector are not part of the contract.
func apiJob(j scheduler.Job) api.Job {
	out := api.Job{CreatedAt: j.CreatedAt, CreatedBy: j.CreatedBy, Enabled: j.Enabled, Id: j.ID, Kind: api.JobKind(j.Kind),
		MaxAttempts: int(j.MaxAttempts), Name: j.Name, Schedule: j.Schedule, SiteId: j.SiteID, TargetId: j.TargetID,
		TargetType: j.TargetType, TimeoutSeconds: int(j.Timeout.Seconds()), UpdatedAt: j.UpdatedAt}
	if j.Interval != nil {
		s := int(j.Interval.Seconds())
		out.IntervalSeconds = &s
	}
	if j.LastRun != nil {
		out.LastRun = &api.JobRunSummary{Id: j.LastRun.ID, Status: api.JobRunStatus(j.LastRun.Status),
			StartedAt: j.LastRun.StartedAt, FinishedAt: j.LastRun.FinishedAt}
	}
	return out
}

// apiJobRun is the public description of a run. The lease and the dedupe key
// stay inside the scheduler.
func apiJobRun(r scheduler.Run) api.JobRun {
	out := api.JobRun{Attempt: int(r.Attempt), CancelRequested: r.CancelRequestedAt != nil, CollectorId: r.CollectorID,
		CorrelationId: r.CorrelationID, CreatedAt: r.CreatedAt, Error: r.Error, FinishedAt: r.FinishedAt, Id: r.ID,
		JobId: r.JobID, Kind: api.JobKind(r.Kind), MaxAttempts: int(r.MaxAttempts), Params: map[string]any{},
		Priority: int(r.Priority), RequestedBy: r.RequestedBy, RunAfter: r.RunAfter, SiteId: r.SiteID,
		StartedAt: r.StartedAt, Status: api.JobRunStatus(r.Status)}
	if len(r.Params) > 0 {
		_ = json.Unmarshal(r.Params, &out.Params)
	}
	var progress api.JobRunProgress
	if len(r.Progress) > 0 && string(r.Progress) != "null" && json.Unmarshal(r.Progress, &progress) == nil {
		out.Progress = &progress
	}
	var stats map[string]int
	if len(r.Stats) > 0 && string(r.Stats) != "null" && json.Unmarshal(r.Stats, &stats) == nil {
		out.Stats = &stats
	}
	return out
}
