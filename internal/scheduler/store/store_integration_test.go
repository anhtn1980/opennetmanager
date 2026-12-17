//go:build integration

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/collector"
	"github.com/anhtn1980/opennetmanager/internal/inventory"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/scheduler"
	"github.com/anhtn1980/opennetmanager/internal/scheduler/store"
)

const lease = time.Minute

func start(t *testing.T) (context.Context, *testdb.DB, *store.Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	d := testdb.New(t)
	return ctx, d, store.New(d.App)
}

func newRun(mod func(*scheduler.NewRun)) scheduler.NewRun {
	n := scheduler.NewRun{SiteID: inventory.DefaultSiteID, CollectorID: collector.BuiltinID, Kind: scheduler.KindDiscoveryScope}
	if mod != nil {
		mod(&n)
	}
	return n
}

func enqueue(t *testing.T, ctx context.Context, s *store.Store, mod func(*scheduler.NewRun)) scheduler.Run {
	t.Helper()
	r, err := s.Enqueue(ctx, newRun(mod))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func exec(t *testing.T, ctx context.Context, p *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := p.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func refused(t *testing.T, ctx context.Context, p *pgxpool.Pool, code, sql string, args ...any) {
	t.Helper()
	_, err := p.Exec(ctx, sql, args...)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != code {
		t.Errorf("%s: error = %v, want SQLSTATE %s", sql, err, code)
	}
}

func get(t *testing.T, ctx context.Context, s *store.Store, id uuid.UUID) scheduler.Run {
	t.Helper()
	r, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// expire puts a run's lease in the past, as if its worker had stopped.
func expire(t *testing.T, ctx context.Context, d *testdb.DB, id uuid.UUID) {
	t.Helper()
	exec(t, ctx, d.Owner, `UPDATE onm.job_run SET lease_expires_at = now() - interval '1 second' WHERE id = $1`, id)
}

func TestEnqueueAndDequeueOrder(t *testing.T) {
	ctx, d, s := start(t)
	other := uuid.New()
	exec(t, ctx, d.Owner, `INSERT INTO onm.collector (id, site_id, name, kind, status) VALUES ($1, $2, 'remote-1', 'remote', 'online')`,
		other, inventory.DefaultSiteID)

	low := enqueue(t, ctx, s, nil)
	if low.Status != scheduler.StatusQueued || low.Priority != scheduler.DefaultPriority || low.MaxAttempts != scheduler.DefaultMaxAttempts ||
		low.Attempt != 0 || string(low.Params) != "{}" || low.CorrelationID == "" || low.ID.Version() != 7 {
		t.Errorf("enqueued run = %+v", low)
	}
	high := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.Priority = 10 })
	later := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.Priority = 1; n.RunAfter = time.Now().Add(time.Hour) })
	elsewhere := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.CollectorID = other; n.Priority = 1 })

	var got []uuid.UUID
	for {
		r, ok, err := s.Dequeue(ctx, collector.BuiltinID, "w1", lease)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if r.Status != scheduler.StatusRunning || r.Attempt != 1 || r.LeaseOwner == nil || *r.LeaseOwner != "w1" ||
			r.LeaseExpiresAt == nil || r.StartedAt == nil || time.Until(*r.LeaseExpiresAt) < 30*time.Second {
			t.Errorf("dequeued run = %+v", r)
		}
		got = append(got, r.ID)
	}
	if len(got) != 2 || got[0] != high.ID || got[1] != low.ID {
		t.Errorf("dequeued %v, want high priority %s then %s; not the future run %s or the other collector's %s",
			got, high.ID, low.ID, later.ID, elsewhere.ID)
	}
	r, ok, err := s.Dequeue(ctx, other, "w2", lease)
	if err != nil || !ok || r.ID != elsewhere.ID {
		t.Errorf("other collector dequeued %v, %t, %v", r.ID, ok, err)
	}
	if _, _, err := s.Dequeue(ctx, collector.BuiltinID, "", lease); err == nil {
		t.Error("dequeue without an owner accepted")
	}
	if _, err := s.Get(ctx, uuid.New()); !errors.Is(err, scheduler.ErrNotFound) {
		t.Errorf("unknown run: %v", err)
	}

	stats := json.RawMessage(`{"hosts_probed":3}`)
	if err := s.Progress(ctx, high.ID, "w1", json.RawMessage(`{"done":1,"total":3,"phase":"probe"}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(ctx, high.ID, "w2", scheduler.StatusSucceeded, nil, ""); !errors.Is(err, scheduler.ErrLeaseLost) {
		t.Errorf("finish by another worker: %v", err)
	}
	if err := s.Finish(ctx, high.ID, "w1", scheduler.StatusRunning, nil, ""); err == nil {
		t.Error("finish with a non-final status accepted")
	}
	if err := s.Finish(ctx, high.ID, "w1", scheduler.StatusSucceeded, stats, ""); err != nil {
		t.Fatal(err)
	}
	done := get(t, ctx, s, high.ID)
	if done.Status != scheduler.StatusSucceeded || done.FinishedAt == nil || done.LeaseOwner != nil || done.Error != nil ||
		!strings.Contains(string(done.Stats), `"hosts_probed": 3`) || !strings.Contains(string(done.Progress), `"phase": "probe"`) {
		t.Errorf("finished run = %+v stats %s progress %s", done, done.Stats, done.Progress)
	}
	if err := s.Finish(ctx, high.ID, "w1", scheduler.StatusSucceeded, nil, ""); !errors.Is(err, scheduler.ErrLeaseLost) {
		t.Errorf("second finish: %v", err)
	}
}

// Eight workers drain one queue: every run is taken exactly once.
func TestConcurrentWorkersNeverShareARun(t *testing.T) {
	ctx, _, s := start(t)
	const runs, workers = 200, 8
	for i := 0; i < runs; i++ {
		enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.Priority = int16(i%5 + 1) })
	}
	var (
		mu    sync.Mutex
		taken = map[uuid.UUID][]string{}
		wg    sync.WaitGroup
		errs  = make(chan error, workers)
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(owner string) {
			defer wg.Done()
			for {
				r, ok, err := s.Dequeue(ctx, collector.BuiltinID, owner, lease)
				if err != nil {
					errs <- err
					return
				}
				if !ok {
					return
				}
				mu.Lock()
				taken[r.ID] = append(taken[r.ID], owner)
				mu.Unlock()
				if err := s.Finish(ctx, r.ID, owner, scheduler.StatusSucceeded, nil, ""); err != nil {
					errs <- err
					return
				}
			}
		}(fmt.Sprintf("worker-%d", w))
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if len(taken) != runs {
		t.Errorf("%d distinct runs executed, want %d", len(taken), runs)
	}
	owners := map[string]bool{}
	for id, by := range taken {
		if len(by) != 1 {
			t.Errorf("run %s executed %d times, by %v", id, len(by), by)
		}
		owners[by[0]] = true
		if r := get(t, ctx, s, id); r.Attempt != 1 || r.Status != scheduler.StatusSucceeded {
			t.Errorf("run %s: attempt %d status %s", id, r.Attempt, r.Status)
		}
	}
	t.Logf("%d runs executed once each by %d workers", len(taken), len(owners))
}

// A run whose worker stopped renewing its lease goes back to the queue, and the
// old worker can no longer touch it.
func TestLeaseExpiryRequeues(t *testing.T) {
	ctx, d, s := start(t)
	run := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.MaxAttempts = 2 })
	r, ok, err := s.Dequeue(ctx, collector.BuiltinID, "crashed", lease)
	if err != nil || !ok || r.ID != run.ID {
		t.Fatalf("dequeue: %v %t %v", r.ID, ok, err)
	}
	if cancel, err := s.Heartbeat(ctx, run.ID, "crashed", lease); err != nil || cancel {
		t.Fatalf("heartbeat on a live lease: %t %v", cancel, err)
	}
	if n, err := s.RequeueExpired(ctx); err != nil || n != 0 {
		t.Errorf("a live lease was requeued: %d %v", n, err)
	}

	expire(t, ctx, d, run.ID)
	if _, err := s.Heartbeat(ctx, run.ID, "crashed", lease); !errors.Is(err, scheduler.ErrLeaseLost) {
		t.Errorf("heartbeat after expiry: %v", err)
	}
	if err := s.Finish(ctx, run.ID, "crashed", scheduler.StatusSucceeded, nil, ""); !errors.Is(err, scheduler.ErrLeaseLost) {
		t.Errorf("finish after expiry: %v", err)
	}
	if n, err := s.RequeueExpired(ctx); err != nil || n != 1 {
		t.Fatalf("requeued %d, %v", n, err)
	}
	back := get(t, ctx, s, run.ID)
	if back.Status != scheduler.StatusQueued || back.LeaseOwner != nil || back.LeaseExpiresAt != nil || back.FinishedAt != nil ||
		back.Error == nil || back.Attempt != 1 {
		t.Errorf("requeued run = %+v", back)
	}

	r, ok, err = s.Dequeue(ctx, collector.BuiltinID, "second", lease)
	if err != nil || !ok || r.ID != run.ID || r.Attempt != 2 {
		t.Fatalf("second dequeue: %+v %t %v", r, ok, err)
	}
	expire(t, ctx, d, run.ID)
	if n, err := s.RequeueExpired(ctx); err != nil || n != 1 {
		t.Fatalf("requeued %d, %v", n, err)
	}
	if last := get(t, ctx, s, run.ID); last.Status != scheduler.StatusTimedOut || last.FinishedAt == nil {
		t.Errorf("run out of attempts = %s, finished %v; want timed_out", last.Status, last.FinishedAt)
	}
	if _, ok, _ := s.Dequeue(ctx, collector.BuiltinID, "third", lease); ok {
		t.Error("a timed-out run was dequeued")
	}
}

func TestRetryUntilAttemptLimit(t *testing.T) {
	ctx, d, s := start(t)
	word := strings.Join([]string{"Amber", "Kestrel", "Orchard", "41"}, "-")
	run := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.MaxAttempts = 2 })

	if _, ok, err := s.Dequeue(ctx, collector.BuiltinID, "w", lease); err != nil || !ok {
		t.Fatal(ok, err)
	}
	retried, err := s.Fail(ctx, run.ID, "w", "connect refused", time.Hour)
	if err != nil || !retried {
		t.Fatalf("first failure: retried %t, %v", retried, err)
	}
	r := get(t, ctx, s, run.ID)
	if r.Status != scheduler.StatusQueued || time.Until(r.RunAfter) < 50*time.Minute || r.Error == nil || *r.Error != "connect refused" {
		t.Errorf("retry = %+v", r)
	}
	if _, ok, _ := s.Dequeue(ctx, collector.BuiltinID, "w", lease); ok {
		t.Error("a retry was taken before its backoff ended")
	}
	exec(t, ctx, d.Owner, `UPDATE onm.job_run SET run_after = now() - interval '1 second' WHERE id = $1`, run.ID)
	if r, ok, err := s.Dequeue(ctx, collector.BuiltinID, "w", lease); err != nil || !ok || r.Attempt != 2 {
		t.Fatalf("second attempt: %+v %t %v", r, ok, err)
	}
	retried, err = s.Fail(ctx, run.ID, "w", "login failed: password="+word+" "+strings.Repeat("x", 5000), time.Hour)
	if err != nil || retried {
		t.Fatalf("last failure: retried %t, %v", retried, err)
	}
	r = get(t, ctx, s, run.ID)
	if r.Status != scheduler.StatusFailed || r.FinishedAt == nil || r.Error == nil {
		t.Fatalf("failed run = %+v", r)
	}
	if strings.Contains(*r.Error, word) || len([]rune(*r.Error)) != scheduler.MaxErrorLength {
		t.Errorf("stored error has %d characters, secret present %t", len([]rune(*r.Error)), strings.Contains(*r.Error, word))
	}
	if _, err := s.Fail(ctx, run.ID, "w", "again", 0); !errors.Is(err, scheduler.ErrLeaseLost) {
		t.Errorf("fail on a finished run: %v", err)
	}
}

// The dedupe key allows one queued or running run, also under concurrency.
func TestDedupeKey(t *testing.T) {
	ctx, _, s := start(t)
	key := "discovery.scope:" + uuid.NewString()
	withKey := func(n *scheduler.NewRun) { n.DedupeKey = &key }

	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Enqueue(ctx, newRun(withKey))
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	won, dup := 0, 0
	for err := range results {
		switch {
		case err == nil:
			won++
		case errors.Is(err, scheduler.ErrDuplicate):
			dup++
		default:
			t.Fatal(err)
		}
	}
	if won != 1 || dup != 7 {
		t.Fatalf("concurrent enqueue with one key: %d accepted, %d duplicates; want 1 and 7", won, dup)
	}

	r, ok, err := s.Dequeue(ctx, collector.BuiltinID, "w", lease)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := s.Enqueue(ctx, newRun(withKey)); !errors.Is(err, scheduler.ErrDuplicate) {
		t.Errorf("enqueue while the keyed run is running: %v", err)
	}
	if err := s.Finish(ctx, r.ID, "w", scheduler.StatusSucceeded, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enqueue(ctx, newRun(withKey)); err != nil {
		t.Errorf("enqueue after the keyed run finished: %v", err)
	}
	if _, err := s.Enqueue(ctx, newRun(nil)); err != nil {
		t.Errorf("runs without a key do not conflict: %v", err)
	}
	if _, err := s.Enqueue(ctx, newRun(nil)); err != nil {
		t.Errorf("runs without a key do not conflict: %v", err)
	}
}

// A queued run is cancelled at once; a running one sees the request on its next
// poll (SEC-033).
func TestCancel(t *testing.T) {
	ctx, _, s := start(t)
	queued := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.RunAfter = time.Now().Add(time.Hour) })
	if st, err := s.RequestCancel(ctx, queued.ID); err != nil || st != scheduler.StatusCancelled {
		t.Errorf("cancel queued: %s %v", st, err)
	}
	if r := get(t, ctx, s, queued.ID); r.CancelRequestedAt == nil || r.FinishedAt == nil {
		t.Errorf("cancelled queued run = %+v", r)
	}

	run := enqueue(t, ctx, s, nil)
	if _, ok, err := s.Dequeue(ctx, collector.BuiltinID, "w", lease); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if requested, err := s.IsCancelRequested(ctx, run.ID); err != nil || requested {
		t.Fatalf("before the request: %t %v", requested, err)
	}
	if st, err := s.RequestCancel(ctx, run.ID); err != nil || st != scheduler.StatusRunning {
		t.Errorf("cancel running: %s %v", st, err)
	}
	if st, err := s.RequestCancel(ctx, run.ID); err != nil || st != scheduler.StatusRunning {
		t.Errorf("second cancel request: %s %v", st, err)
	}
	if requested, err := s.IsCancelRequested(ctx, run.ID); err != nil || !requested {
		t.Errorf("IsCancelRequested after the request: %t %v", requested, err)
	}
	if requested, err := s.Heartbeat(ctx, run.ID, "w", lease); err != nil || !requested {
		t.Errorf("heartbeat after the request: %t %v", requested, err)
	}
	if err := s.Finish(ctx, run.ID, "w", scheduler.StatusCancelled, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestCancel(ctx, run.ID); !errors.Is(err, scheduler.ErrFinished) {
		t.Errorf("cancel finished: %v", err)
	}
	if _, err := s.RequestCancel(ctx, uuid.New()); !errors.Is(err, scheduler.ErrNotFound) {
		t.Errorf("cancel unknown: %v", err)
	}
	if _, err := s.IsCancelRequested(ctx, uuid.New()); !errors.Is(err, scheduler.ErrNotFound) {
		t.Errorf("IsCancelRequested unknown: %v", err)
	}

	// A failure after a cancel request ends the run instead of retrying it.
	retry := enqueue(t, ctx, s, nil)
	if _, ok, err := s.Dequeue(ctx, collector.BuiltinID, "w", lease); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := s.RequestCancel(ctx, retry.ID); err != nil {
		t.Fatal(err)
	}
	if retried, err := s.Fail(ctx, retry.ID, "w", "stopped", time.Second); err != nil || retried {
		t.Errorf("fail after cancel: retried %t %v", retried, err)
	}
	if r := get(t, ctx, s, retry.ID); r.Status != scheduler.StatusCancelled {
		t.Errorf("status after cancel and failure = %s", r.Status)
	}
}

func TestSecretsAreRefused(t *testing.T) {
	ctx, d, s := start(t)
	word := strings.Join([]string{"Amber", "Kestrel", "Orchard", "41"}, "-")
	_, err := s.Enqueue(ctx, newRun(func(n *scheduler.NewRun) {
		n.Params = json.RawMessage(`{"snmp":{"community":"` + word + `"}}`)
	}))
	if !errors.Is(err, scheduler.ErrSecretInParams) {
		t.Errorf("secret in params: %v", err)
	}
	cred := uuid.NewString()
	r := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.Params = json.RawMessage(`{"credential_id":"` + cred + `"}`) })
	if !strings.Contains(string(r.Params), cred) {
		t.Errorf("params = %s", r.Params)
	}
	var found bool
	if err := d.Owner.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM onm.job_run WHERE row_to_json(job_run)::text LIKE '%' || $1 || '%')`,
		word).Scan(&found); err != nil || found {
		t.Errorf("secret stored: %t %v", found, err)
	}
	refused(t, ctx, d.Owner, "23514", `UPDATE onm.job_run SET error = repeat('x', 4001) WHERE id = $1`, r.ID)
}

func TestConstraints(t *testing.T) {
	ctx, d, s := start(t)
	r := enqueue(t, ctx, s, nil)
	refused(t, ctx, d.Owner, "23514", `UPDATE onm.job_run SET status = 'paused' WHERE id = $1`, r.ID)
	refused(t, ctx, d.Owner, "23514", `UPDATE onm.job_run SET kind = 'discovery' WHERE id = $1`, r.ID)
	refused(t, ctx, d.Owner, "23503", `UPDATE onm.job_run SET job_id = $2 WHERE id = $1`, r.ID, uuid.New())

	job := uuid.New()
	exec(t, ctx, d.App, `INSERT INTO onm.job (id, site_id, kind, name, schedule) VALUES ($1, $2, 'discovery.scope', 'nightly', '0 2 * * *')`,
		job, inventory.DefaultSiteID)
	var timeout time.Duration
	var attempts int16
	var enabled bool
	if err := d.App.QueryRow(ctx, `SELECT timeout, max_attempts, enabled FROM onm.job WHERE id = $1`, job).Scan(&timeout, &attempts, &enabled); err != nil {
		t.Fatal(err)
	}
	if timeout != 30*time.Minute || attempts != 3 || !enabled {
		t.Errorf("job defaults: timeout %s, attempts %d, enabled %t", timeout, attempts, enabled)
	}
	refused(t, ctx, d.App, "23514", `UPDATE onm.job SET "interval" = '60 seconds' WHERE id = $1`, job)
	refused(t, ctx, d.App, "23514", `UPDATE onm.job SET kind = 'poll' WHERE id = $1`, job)
	refused(t, ctx, d.App, "23514", `UPDATE onm.job SET max_attempts = 0 WHERE id = $1`, job)

	jr := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.JobID = &job; n.Kind = scheduler.KindDiscoveryScope })
	if jr.JobID == nil || *jr.JobID != job {
		t.Errorf("job id = %v", jr.JobID)
	}
}

// Finished runs older than 90 days are deleted in batches by the maintenance
// role; recent and unfinished runs stay.
func TestRetention(t *testing.T) {
	ctx, d, s := start(t)
	old := enqueue(t, ctx, s, nil)
	recent := enqueue(t, ctx, s, nil)
	queued := enqueue(t, ctx, s, nil)
	exec(t, ctx, d.Owner, `UPDATE onm.job_run SET status = 'succeeded', finished_at = now() - interval '91 days' WHERE id = $1`, old.ID)
	exec(t, ctx, d.Owner, `UPDATE onm.job_run SET status = 'failed', finished_at = now() - interval '89 days' WHERE id = $1`, recent.ID)
	exec(t, ctx, d.Owner, `INSERT INTO onm.job_run (id, site_id, collector_id, kind, status, max_attempts, correlation_id, finished_at)
		SELECT gen_random_uuid(), $1, $2, 'poll.health', 'succeeded', 1, 'bulk', now() - interval '100 days'
		FROM generate_series(1, 5003)`, inventory.DefaultSiteID, collector.BuiltinID)

	refused(t, ctx, d.Maint, "42501", `UPDATE onm.job_run SET priority = 1`)
	refused(t, ctx, d.Maint, "42501", `DELETE FROM onm.job`)

	if _, err := s.DeleteFinished(ctx, time.Time{}); err == nil {
		t.Error("retention without a time accepted")
	}
	n, err := store.New(d.Maint).DeleteFinished(ctx, time.Now())
	if err != nil || n != 5004 {
		t.Fatalf("deleted %d, %v; want 5004 in two batches", n, err)
	}
	if _, err := s.Get(ctx, old.ID); !errors.Is(err, scheduler.ErrNotFound) {
		t.Errorf("old run kept: %v", err)
	}
	for _, id := range []uuid.UUID{recent.ID, queued.ID} {
		get(t, ctx, s, id)
	}
}

func TestEnqueueChecksTheSite(t *testing.T) {
	ctx, d, s := start(t)
	site, remote, job, otherJob := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(t, ctx, d.Owner, `INSERT INTO onm.site (id, slug, name) VALUES ($1, 'branch', 'Branch')`, site)
	exec(t, ctx, d.Owner, `INSERT INTO onm.collector (id, site_id, name, kind, status) VALUES ($1, $2, 'branch-1', 'remote', 'online')`,
		remote, site)
	exec(t, ctx, d.App, `INSERT INTO onm.job (id, site_id, kind, name) VALUES ($1, $2, 'discovery.scope', 'here'), ($3, $4, 'discovery.scope', 'there')`,
		job, inventory.DefaultSiteID, otherJob, site)

	for name, mod := range map[string]func(*scheduler.NewRun){
		"collector of another site": func(n *scheduler.NewRun) { n.CollectorID = remote },
		"unknown collector":         func(n *scheduler.NewRun) { n.CollectorID = uuid.New() },
		"job of another site":       func(n *scheduler.NewRun) { n.JobID = &otherJob },
		"unknown job":               func(n *scheduler.NewRun) { id := uuid.New(); n.JobID = &id },
	} {
		if _, err := s.Enqueue(ctx, newRun(mod)); !errors.Is(err, scheduler.ErrSiteMismatch) {
			t.Errorf("%s: %v, want ErrSiteMismatch", name, err)
		}
	}
	if r := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.JobID = &job }); r.JobID == nil || *r.JobID != job {
		t.Errorf("run of a job at its site = %+v", r)
	}
	if r := enqueue(t, ctx, s, func(n *scheduler.NewRun) { n.SiteID, n.CollectorID = site, remote }); r.SiteID != site {
		t.Errorf("run at the branch = %+v", r)
	}
	var n int
	if err := d.App.QueryRow(ctx, `SELECT count(*) FROM onm.job_run`).Scan(&n); err != nil || n != 2 {
		t.Errorf("%d runs stored, %v", n, err)
	}
}
