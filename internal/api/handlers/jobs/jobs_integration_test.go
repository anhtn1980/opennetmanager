//go:build integration

package jobs_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const siteOne = "00000000-0000-7000-8000-000000000001"

type page[T any] struct {
	Items []T `json:"items"`
	Page  struct {
		Limit      int     `json:"limit"`
		NextCursor *string `json:"next_cursor"`
	} `json:"page"`
}

type job struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	IntervalSeconds *int      `json:"interval_seconds"`
	TimeoutSeconds  int       `json:"timeout_seconds"`
	LastRun         *struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
	} `json:"last_run"`
}

type run struct {
	ID              uuid.UUID      `json:"id"`
	Status          string         `json:"status"`
	CancelRequested bool           `json:"cancel_requested"`
	Params          map[string]any `json:"params"`
}

// TestJobsVertical covers CARD-M1-38 for jobs: lists with filters and cursor
// pagination, no lease or dedupe key in any answer, and the audited cancel of a
// queued and a running run (SEC-033, SEC-040).
func TestJobsVertical(t *testing.T) {
	c, db, u := setup(t)
	ctx := t.Context()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Owner.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	jobs := map[string]uuid.UUID{}
	for _, name := range []string{"backup", "discover", "poll", "retired"} {
		jobs[name] = uuid.New()
		exec(`INSERT INTO onm.job (id, site_id, kind, name, "interval", timeout) VALUES ($1, $2, $3, $4, '15 minutes', '2 minutes')`,
			jobs[name], siteOne, map[bool]string{true: "poll.health", false: "discovery.scope"}[name == "poll"], name)
	}
	exec(`UPDATE onm.job SET deleted_at = now() WHERE id = $1`, jobs["retired"])
	var collector uuid.UUID
	if err := db.Owner.QueryRow(ctx, `SELECT id FROM onm.collector LIMIT 1`).Scan(&collector); err != nil {
		t.Fatal(err)
	}
	runs := make([]uuid.UUID, 4)
	for i := range runs {
		runs[i] = uuid.New()
		exec(`INSERT INTO onm.job_run (id, job_id, site_id, collector_id, kind, status, max_attempts, correlation_id, dedupe_key, params, created_at)
			VALUES ($1, $2, $3, $4, 'discovery.scope', 'queued', 3, 'corr', $5, '{"scope_id":"s1"}', now() - make_interval(mins => $6))`,
			runs[i], jobs["discover"], siteOne, collector, "dedupe-"+runs[i].String(), 10-i)
	}
	// Run 1 is running under a lease; run 0 has failed.
	exec(`UPDATE onm.job_run SET status = 'running', started_at = now(), lease_owner = 'worker-secret-owner',
		lease_expires_at = now() + interval '1 minute', dedupe_key = NULL WHERE id = $1`, runs[1])
	exec(`UPDATE onm.job_run SET status = 'failed', started_at = now(), finished_at = now(), dedupe_key = NULL WHERE id = $1`, runs[0])

	viewer := login(t, c, "val", valSecret)
	operator := login(t, c, "op", opSecret)

	// Job definitions: name order, two per page, the deleted one left out.
	var names []string
	path := "/api/v1/jobs?limit=2"
	for range 5 {
		w := c.do(call{method: http.MethodGet, path: path, cookie: viewer})
		expect(t, w, http.StatusOK, "")
		p := decode[page[job]](t, w)
		for _, j := range p.Items {
			names = append(names, j.Name)
		}
		if p.Page.NextCursor == nil {
			break
		}
		path = "/api/v1/jobs?limit=2&cursor=" + url.QueryEscape(*p.Page.NextCursor)
	}
	if !slices.Equal(names, []string{"backup", "discover", "poll"}) {
		t.Fatalf("jobs %v", names)
	}
	w := c.do(call{method: http.MethodGet, path: "/api/v1/jobs?kind=poll.health&sort=-name", cookie: viewer})
	expect(t, w, http.StatusOK, "")
	if p := decode[page[job]](t, w); len(p.Items) != 1 || p.Items[0].Name != "poll" {
		t.Fatalf("kind filter %s", w.Body)
	}
	// A cursor belongs to its listing.
	w = c.do(call{method: http.MethodGet, path: "/api/v1/jobs?limit=1", cookie: viewer})
	cursor := *decode[page[job]](t, w).Page.NextCursor
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/jobs?limit=1&sort=-name&cursor=" + url.QueryEscape(cursor), cookie: viewer}),
		http.StatusBadRequest, "")

	w = c.do(call{method: http.MethodGet, path: "/api/v1/jobs/" + jobs["discover"].String(), cookie: viewer})
	expect(t, w, http.StatusOK, "")
	if j := decode[job](t, w); j.IntervalSeconds == nil || *j.IntervalSeconds != 900 || j.TimeoutSeconds != 120 ||
		j.LastRun == nil || j.LastRun.ID != runs[3] || j.LastRun.Status != "queued" {
		t.Fatalf("job %s", w.Body)
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/jobs/" + jobs["retired"].String(), cookie: viewer}), http.StatusNotFound, "not-found")

	// Runs: newest first by default, filters, every page free of hidden fields.
	var order []uuid.UUID
	path = "/api/v1/job-runs?limit=3"
	for range 5 {
		w := c.do(call{method: http.MethodGet, path: path, cookie: viewer})
		expect(t, w, http.StatusOK, "")
		if strings.Contains(w.Body.String(), "lease") || strings.Contains(w.Body.String(), "dedupe") {
			t.Fatalf("hidden field: %s", w.Body)
		}
		p := decode[page[run]](t, w)
		for _, r := range p.Items {
			order = append(order, r.ID)
		}
		if p.Page.NextCursor == nil {
			break
		}
		path = "/api/v1/job-runs?limit=3&cursor=" + url.QueryEscape(*p.Page.NextCursor)
	}
	if !slices.Equal(order, []uuid.UUID{runs[3], runs[2], runs[1], runs[0]}) {
		t.Fatalf("runs %v, want %v", order, runs)
	}
	w = c.do(call{method: http.MethodGet, path: "/api/v1/job-runs?status=running,failed&sort=created_at", cookie: viewer})
	expect(t, w, http.StatusOK, "")
	if p := decode[page[run]](t, w); len(p.Items) != 2 || p.Items[0].ID != runs[0] || p.Items[1].ID != runs[1] {
		t.Fatalf("status filter %s", w.Body)
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/job-runs?since=2030-01-01T00:00:00Z&until=2029-01-01T00:00:00Z", cookie: viewer}),
		http.StatusUnprocessableEntity, "validation-failed")
	w = c.do(call{method: http.MethodGet, path: "/api/v1/job-runs/" + runs[1].String(), cookie: viewer})
	expect(t, w, http.StatusOK, "")
	if r := decode[run](t, w); r.Status != "running" || r.Params["scope_id"] != "s1" || strings.Contains(w.Body.String(), "lease") {
		t.Fatalf("run %s", w.Body)
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/job-runs/" + uuid.NewString(), cookie: viewer}), http.StatusNotFound, "not-found")

	// Cancel: a viewer may not; a queued run ends at once; a running run is
	// asked to stop; a finished run cannot be cancelled.
	cancel := func(cookie string, id uuid.UUID) call {
		return call{method: http.MethodPost, path: "/api/v1/job-runs/" + id.String() + "/cancel", cookie: cookie}
	}
	expect(t, c.do(cancel(viewer, runs[3])), http.StatusForbidden, "permission-denied")
	w = c.do(cancel(operator, runs[3]))
	expect(t, w, http.StatusAccepted, "")
	if r := decode[run](t, w); r.Status != "cancelled" || !r.CancelRequested {
		t.Fatalf("cancel queued %s", w.Body)
	}
	w = c.do(cancel(operator, runs[1]))
	expect(t, w, http.StatusAccepted, "")
	if r := decode[run](t, w); r.Status != "running" || !r.CancelRequested || strings.Contains(w.Body.String(), "lease") {
		t.Fatalf("cancel running %s", w.Body)
	}
	expect(t, c.do(cancel(operator, runs[0])), http.StatusConflict, "job-not-cancellable")
	expect(t, c.do(cancel(operator, runs[3])), http.StatusConflict, "job-not-cancellable")
	expect(t, c.do(cancel(operator, uuid.New())), http.StatusNotFound, "not-found")

	// SEC-040: one record per accepted cancel, none for a refused one.
	for i, want := range [][]string{nil, {"job.cancelled"}, nil, {"job.cancelled"}} {
		if got := auditActions(t, db, runs[i]); !slices.Equal(got, want) {
			t.Errorf("run %d audit %v, want %v", i, got, want)
		}
	}
	var actor uuid.UUID
	if err := db.Owner.QueryRow(ctx, `SELECT actor_id FROM onm.audit_record WHERE target_id = $1`, runs[3]).Scan(&actor); err != nil || actor != u.op {
		t.Errorf("actor %v (%v), want the operator", actor, err)
	}
}
