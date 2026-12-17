//go:build integration

package maintenance_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/maintenance"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// fakeTicker is the test clock of the loop: a tick is sent by hand.
type fakeTicker struct {
	ticks   chan time.Time
	stopped atomic.Bool
}

func (f *fakeTicker) newTicker(time.Duration) (<-chan time.Time, func()) {
	return f.ticks, func() { f.stopped.Store(true) }
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newRunner(t *testing.T, locks *pgxpool.Pool, tasks []maintenance.Task, now time.Time, tick *fakeTicker) (*maintenance.Runner, *metrics.Registry, *syncBuffer) {
	t.Helper()
	reg, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	log := &syncBuffer{}
	o := maintenance.Options{
		Locks: locks, Metrics: reg, Logger: slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Tasks: tasks, Now: func() time.Time { return now },
	}
	if tick != nil {
		o.NewTicker = tick.newTicker
	}
	r, err := maintenance.New(o)
	if err != nil {
		t.Fatal(err)
	}
	return r, reg, log
}

// scrape returns the metrics text of reg.
func scrape(t *testing.T, reg *metrics.Registry) string {
	t.Helper()
	w := httptest.NewRecorder()
	reg.ManagementHandler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, metrics.Path, nil))
	return w.Body.String()
}

func hasMetric(t *testing.T, reg *metrics.Registry, line string) bool {
	t.Helper()
	return slices.Contains(strings.Split(scrape(t, reg), "\n"), line)
}

// One failing and one panicking task do not stop the others; each failure is
// logged and counted, and every task gets the fake clock's time.
func TestRunOnceIsolatesFailures(t *testing.T) {
	d := testdb.New(t)
	now := time.Date(2030, 5, 6, 7, 8, 9, 0, time.UTC)
	var seen []time.Time
	tasks := []maintenance.Task{
		{Name: "fails", Run: func(context.Context, time.Time) (int64, error) { return 2, errors.New("boom") }},
		{Name: "panics", Run: func(context.Context, time.Time) (int64, error) { panic("bad task") }},
		{Name: "works", Run: func(_ context.Context, at time.Time) (int64, error) { seen = append(seen, at); return 3, nil }},
	}
	r, reg, log := newRunner(t, d.App, tasks, now, nil)
	res := r.RunOnce(testContext(t))
	if len(res) != 3 {
		t.Fatalf("results: %+v", res)
	}
	if res[0].Err == nil || res[0].Rows != 2 || res[1].Err == nil || !strings.Contains(res[1].Err.Error(), "panic") {
		t.Errorf("failures not reported: %+v", res[:2])
	}
	if res[2].Err != nil || res[2].Rows != 3 || res[2].Skipped || len(seen) != 1 || !seen[0].Equal(now) {
		t.Errorf("working task: %+v, saw %v", res[2], seen)
	}
	if !hasMetric(t, reg, `onm_maintenance_failures_total{task="fails"} 1`) ||
		!hasMetric(t, reg, `onm_maintenance_failures_total{task="panics"} 1`) ||
		!hasMetric(t, reg, `onm_maintenance_failures_total{task="works"} 0`) {
		t.Error("onm_maintenance_failures_total does not count the failed tasks")
	}
	out := log.String()
	for _, want := range []string{"task=works", "rows=3", "duration_ms=", "task=fails", "error=boom"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
	// The locks were released: a second run takes them again.
	for _, res := range r.RunOnce(testContext(t)) {
		if res.Skipped {
			t.Errorf("%s skipped on the second run", res.Task)
		}
	}
}

// Two instances: while one runs a task, the other skips it, and runs it again
// once the lock is free.
func TestTwoInstancesNeverOverlap(t *testing.T) {
	d := testdb.New(t)
	now := time.Now()
	entered, release := make(chan struct{}), make(chan struct{})
	var running, maxRunning atomic.Int32
	task := func(block bool) maintenance.Task {
		return maintenance.Task{Name: "shared", Run: func(context.Context, time.Time) (int64, error) {
			n := running.Add(1)
			defer running.Add(-1)
			if n > maxRunning.Load() {
				maxRunning.Store(n)
			}
			if block {
				close(entered)
				<-release
			}
			return 1, nil
		}}
	}
	first, _, _ := newRunner(t, d.App, []maintenance.Task{task(true)}, now, nil)
	second, _, _ := newRunner(t, d.App, []maintenance.Task{task(false)}, now, nil)

	done := make(chan []maintenance.Result)
	go func() { done <- first.RunOnce(testContext(t)) }()
	<-entered
	res := second.RunOnce(testContext(t))
	if len(res) != 1 || !res[0].Skipped || res[0].Err != nil {
		t.Errorf("second instance did not skip the locked task: %+v", res)
	}
	close(release)
	if res := <-done; res[0].Err != nil || res[0].Skipped {
		t.Errorf("first instance: %+v", res)
	}
	if res := second.RunOnce(testContext(t)); res[0].Skipped || res[0].Err != nil {
		t.Errorf("second instance after the release: %+v", res)
	}
	if maxRunning.Load() != 1 {
		t.Errorf("the task ran %d times at once", maxRunning.Load())
	}
}

// The loop runs once at start and once per tick, and Stop ends it.
func TestLoopRunsAtStartAndOnTick(t *testing.T) {
	d := testdb.New(t)
	runs := make(chan struct{}, 10)
	tick := &fakeTicker{ticks: make(chan time.Time)}
	r, _, _ := newRunner(t, d.App, []maintenance.Task{{Name: "count", Run: func(context.Context, time.Time) (int64, error) {
		runs <- struct{}{}
		return 0, nil
	}}}, time.Now(), tick)
	ctx := testContext(t)
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(ctx); err == nil {
		t.Error("a second Start was accepted")
	}
	wait := func(what string) {
		t.Helper()
		select {
		case <-runs:
		case <-time.After(30 * time.Second):
			t.Fatalf("no run %s", what)
		}
	}
	wait("at start")
	tick.ticks <- time.Now()
	wait("after a tick")
	if err := r.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if !tick.stopped.Load() {
		t.Error("the ticker was not stopped")
	}
	select {
	case tick.ticks <- time.Now():
		t.Error("the loop still receives ticks after Stop")
	case <-time.After(100 * time.Millisecond):
	}
}

// Cancelling the context given to Start ends the loop as Stop does: no task
// starts after it.
func TestLoopEndsWithItsContext(t *testing.T) {
	d := testdb.New(t)
	runs := make(chan struct{}, 10)
	tick := &fakeTicker{ticks: make(chan time.Time)}
	r, _, _ := newRunner(t, d.App, []maintenance.Task{{Name: "count", Run: func(context.Context, time.Time) (int64, error) {
		runs <- struct{}{}
		return 0, nil
	}}}, time.Now(), tick)
	ctx, cancel := context.WithCancel(testContext(t))
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-runs:
	case <-time.After(30 * time.Second):
		t.Fatal("no run at start")
	}
	cancel()
	deadline := time.Now().Add(30 * time.Second)
	for !tick.stopped.Load() {
		if time.Now().After(deadline) {
			t.Fatal("the loop did not end when its context was cancelled")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case tick.ticks <- time.Now():
		t.Error("the loop still receives ticks after its context ended")
	case <-time.After(100 * time.Millisecond):
	}
	if err := r.Stop(testContext(t)); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Errorf("%d task runs after the context ended", len(runs))
	}
}

func partitionNames(t *testing.T, d *testdb.DB, table string) []string {
	t.Helper()
	rows, err := d.Admin.Query(testContext(t), `SELECT c.relname::text FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = ('onm.' || $1)::regclass ORDER BY 1`, table)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The partitions task creates the partitions ahead, refreshes the gauge and
// drops expired ones, but drops nothing while the server clock is far from the
// database clock.
func TestPartitionsTask(t *testing.T) {
	d := testdb.New(t)
	ctx := testContext(t)
	if _, err := d.Owner.Exec(ctx, `CREATE TABLE onm.t_maint (at timestamptz NOT NULL) PARTITION BY RANGE (at);
		ALTER TABLE onm.t_maint OWNER TO onm_maint`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Maint.Exec(ctx, `CREATE TABLE onm.t_maint_p202001 PARTITION OF onm.t_maint
		FOR VALUES FROM ('2020-01-01 00:00:00+00') TO ('2020-02-01 00:00:00+00')`); err != nil {
		t.Fatal(err)
	}
	reg, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	m, err := partman.New(d.Maint, reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Register("t_maint", partman.Monthly, 0, partman.Retention{Months: 3}, nil); err != nil {
		t.Fatal(err)
	}
	var dbNow time.Time
	if err := d.App.QueryRow(ctx, "SELECT now()").Scan(&dbNow); err != nil {
		t.Fatal(err)
	}

	// The server clock is a day ahead of the database: partitions are created,
	// the expired one stays.
	skewed := maintenance.Partitions(m, func(context.Context) (time.Time, error) { return dbNow.Add(-24 * time.Hour), nil })
	n, err := skewed.Run(ctx, dbNow)
	if !errors.Is(err, maintenance.ErrClockSkew) || n != 3 {
		t.Fatalf("skewed run: %d, %v", n, err)
	}
	got := partitionNames(t, d, "t_maint")
	if len(got) != 4 || got[0] != "t_maint_p202001" {
		t.Errorf("after the skewed run: %v", got)
	}
	if missing, err := m.Check(ctx, dbNow); err != nil || len(missing) != 0 {
		t.Errorf("readiness check after the run: %v, %v", missing, err)
	}

	task := maintenance.Partitions(m, maintenance.PoolNow(d.Maint))
	if task.Name != "partitions" {
		t.Errorf("task name %q", task.Name)
	}
	n, err = task.Run(ctx, dbNow)
	if err != nil || n != 1 {
		t.Fatalf("run: %d, %v", n, err)
	}
	got = partitionNames(t, d, "t_maint")
	if len(got) != 3 || strings.HasPrefix(got[0], "t_maint_p2020") {
		t.Errorf("expired partition not dropped: %v", got)
	}
	if !hasMetric(t, reg, `onm_partition_count{parent="t_maint"} 3`) {
		t.Errorf("onm_partition_count{t_maint} is not 3:\n%s", scrape(t, reg))
	}
}
