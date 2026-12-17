//go:build integration

package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/inventory"
	"github.com/anhtn1980/opennetmanager/internal/scheduler"
	"github.com/anhtn1980/opennetmanager/internal/scheduler/store"
)

// pageJobs walks every page of q, two at a time.
func pageJobs(t *testing.T, ctx context.Context, s *store.Store, q scheduler.JobQuery) []string {
	t.Helper()
	var names []string
	q.Limit = 2
	for range 10 {
		jobs, keys, err := s.ListJobs(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range jobs {
			names = append(names, j.Name)
		}
		if len(jobs) < 2 {
			return names
		}
		q.After = &scheduler.Cursor{Value: keys[len(keys)-1], ID: jobs[len(jobs)-1].ID}
	}
	t.Fatal("too many pages")
	return nil
}

func TestListJobs(t *testing.T) {
	ctx, d, s := start(t)
	ids := map[string]uuid.UUID{}
	for i, n := range []string{"c", "a", "e", "b", "d"} {
		id := uuid.New()
		ids[n] = id
		kind := "discovery.scope"
		if i%2 == 1 {
			kind = "poll.health"
		}
		exec(t, ctx, d.Owner, `INSERT INTO onm.job (id, site_id, kind, name, "interval", timeout, enabled, created_at)
			VALUES ($1, $2, $3, $4, '5 minutes', '90 seconds', $5, now() - make_interval(mins => $6))`,
			id, inventory.DefaultSiteID, kind, n, i != 4, i)
	}
	exec(t, ctx, d.Owner, `INSERT INTO onm.job (id, site_id, kind, name, deleted_at) VALUES ($1, $2, 'poll.health', 'gone', now())`,
		uuid.New(), inventory.DefaultSiteID)

	if got := pageJobs(t, ctx, s, scheduler.JobQuery{}); fmtList(got) != "a b c d e" {
		t.Errorf("by name = %v", got)
	}
	if got := pageJobs(t, ctx, s, scheduler.JobQuery{Desc: true}); fmtList(got) != "e d c b a" {
		t.Errorf("by name desc = %v", got)
	}
	// Created c (0 min ago), a (1), e (2), b (3), d (4).
	if got := pageJobs(t, ctx, s, scheduler.JobQuery{Sort: scheduler.SortCreatedAt}); fmtList(got) != "d b e a c" {
		t.Errorf("by created_at = %v", got)
	}
	if got := pageJobs(t, ctx, s, scheduler.JobQuery{Kinds: []scheduler.Kind{"poll.health"}}); fmtList(got) != "a b" {
		t.Errorf("kind filter = %v", got)
	}
	off := false
	if got := pageJobs(t, ctx, s, scheduler.JobQuery{Enabled: &off}); fmtList(got) != "d" {
		t.Errorf("enabled filter = %v", got)
	}
	if _, _, err := s.ListJobs(ctx, scheduler.JobQuery{Sort: "lease_owner", Limit: 1}); err == nil {
		t.Error("unknown sort accepted")
	}
	if _, _, err := s.ListJobs(ctx, scheduler.JobQuery{Sort: scheduler.SortCreatedAt, Limit: 1,
		After: &scheduler.Cursor{Value: "not a time"}}); err == nil {
		t.Error("bad cursor accepted")
	}

	j, err := s.GetJob(ctx, ids["a"])
	if err != nil {
		t.Fatal(err)
	}
	if j.Interval == nil || *j.Interval != 5*time.Minute || j.Timeout != 90*time.Second || j.LastRun != nil {
		t.Errorf("job = %+v", j)
	}
	r := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.JobID = &j.ID })
	if j, err = s.GetJob(ctx, ids["a"]); err != nil || j.LastRun == nil || j.LastRun.ID != r.ID || j.LastRun.Status != scheduler.StatusQueued {
		t.Errorf("last run = %+v, %v", j.LastRun, err)
	}
	if _, err := s.GetJob(ctx, uuid.New()); !errors.Is(err, scheduler.ErrJobNotFound) {
		t.Errorf("unknown job: %v", err)
	}
}

func TestListRuns(t *testing.T) {
	ctx, d, s := start(t)
	var runs []scheduler.Run
	for i := range 5 {
		r := enqueue(t, ctx, s, nil)
		exec(t, ctx, d.Owner, `UPDATE onm.job_run SET created_at = now() - make_interval(mins => $2) WHERE id = $1`, r.ID, 10-i)
		runs = append(runs, r)
	}
	// Runs 1 and 3 have started, 3 first.
	exec(t, ctx, d.Owner, `UPDATE onm.job_run SET status = 'running', started_at = now() - interval '1 minute' WHERE id = $1`, runs[1].ID)
	exec(t, ctx, d.Owner, `UPDATE onm.job_run SET status = 'running', started_at = now() - interval '2 minutes' WHERE id = $1`, runs[3].ID)

	walk := func(q scheduler.RunQuery) []uuid.UUID {
		var out []uuid.UUID
		q.Limit = 2
		for range 10 {
			page, keys, err := s.ListRuns(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range page {
				out = append(out, r.ID)
			}
			if len(page) < 2 {
				return out
			}
			q.After = &scheduler.Cursor{Value: keys[len(keys)-1], ID: page[len(page)-1].ID}
		}
		t.Fatal("too many pages")
		return nil
	}
	same := func(name string, got []uuid.UUID, want ...int) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: %d runs, want %d", name, len(got), len(want))
			return
		}
		for i, w := range want {
			if got[i] != runs[w].ID {
				t.Errorf("%s: position %d is not run %d", name, i, w)
			}
		}
	}
	same("created asc", walk(scheduler.RunQuery{}), 0, 1, 2, 3, 4)
	same("created desc", walk(scheduler.RunQuery{Desc: true}), 4, 3, 2, 1, 0)
	// Unstarted runs sort first ascending, by id among themselves.
	got := walk(scheduler.RunQuery{Sort: scheduler.SortStartedAt})
	if len(got) != 5 || got[3] != runs[3].ID || got[4] != runs[1].ID {
		t.Errorf("started asc = %v", got)
	}
	got = walk(scheduler.RunQuery{Sort: scheduler.SortStartedAt, Desc: true})
	if len(got) != 5 || got[0] != runs[1].ID || got[1] != runs[3].ID {
		t.Errorf("started desc = %v", got)
	}
	same("status", walk(scheduler.RunQuery{Statuses: []scheduler.Status{scheduler.StatusRunning}}), 1, 3)
	since := time.Now().Add(-8*time.Minute - 30*time.Second)
	until := time.Now().Add(-6*time.Minute - 30*time.Second)
	same("window", walk(scheduler.RunQuery{Since: &since, Until: &until}), 2, 3)
}

func TestRequestCancelTx(t *testing.T) {
	ctx, _, s := start(t)
	r := enqueue(t, ctx, s, nil)
	// A rolled-back transaction leaves the run queued.
	errStop := errors.New("stop")
	err := s.InTx(ctx, func(tx pgx.Tx) error {
		if st, err := s.RequestCancelTx(ctx, tx, r.ID); err != nil || st != scheduler.StatusCancelled {
			t.Errorf("cancel = %v, %v", st, err)
		}
		return errStop
	})
	if !errors.Is(err, errStop) || get(t, ctx, s, r.ID).Status != scheduler.StatusQueued {
		t.Fatalf("rollback: %v, %v", err, get(t, ctx, s, r.ID).Status)
	}
	if err := s.InTx(ctx, func(tx pgx.Tx) error {
		_, err := s.RequestCancelTx(ctx, tx, r.ID)
		return err
	}); err != nil || get(t, ctx, s, r.ID).Status != scheduler.StatusCancelled {
		t.Fatalf("commit: %v", err)
	}
	if err := s.InTx(ctx, func(tx pgx.Tx) error {
		_, err := s.RequestCancelTx(ctx, tx, r.ID)
		return err
	}); !errors.Is(err, scheduler.ErrFinished) {
		t.Errorf("finished run: %v", err)
	}
	if err := s.InTx(ctx, func(tx pgx.Tx) error {
		_, err := s.RequestCancelTx(ctx, tx, uuid.New())
		return err
	}); !errors.Is(err, scheduler.ErrNotFound) {
		t.Errorf("unknown run: %v", err)
	}
}

func fmtList(s []string) string { return strings.Join(s, " ") }

func TestSiteInUse(t *testing.T) {
	ctx, d, s := start(t)
	site := uuid.New()
	exec(t, ctx, d.Owner, `INSERT INTO onm.site (id, slug, name) VALUES ($1, 'spare', 'Spare')`, site)
	used := func() bool {
		t.Helper()
		var out bool
		err := s.InTx(ctx, func(tx pgx.Tx) error {
			var err error
			out, err = store.SiteInUse(ctx, tx, site)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if used() {
		t.Error("empty site in use")
	}
	job := uuid.New()
	exec(t, ctx, d.Owner, `INSERT INTO onm.job (id, site_id, kind, name) VALUES ($1, $2, 'poll.health', 'j')`, job, site)
	if !used() {
		t.Error("site with a job not in use")
	}
	exec(t, ctx, d.Owner, `UPDATE onm.job SET deleted_at = now() WHERE id = $1`, job)
	if used() {
		t.Error("deleted job keeps the site in use")
	}
	run := uuid.New()
	exec(t, ctx, d.Owner, `INSERT INTO onm.job_run (id, site_id, collector_id, kind, status, correlation_id, max_attempts)
		SELECT $1, $2, id, 'poll.health', 'queued', 'c', 1 FROM onm.collector LIMIT 1`, run, site)
	if !used() {
		t.Error("site with a queued run not in use")
	}
	exec(t, ctx, d.Owner, `UPDATE onm.job_run SET status = 'cancelled', finished_at = now() WHERE id = $1`, run)
	if used() {
		t.Error("finished run keeps the site in use")
	}
}
