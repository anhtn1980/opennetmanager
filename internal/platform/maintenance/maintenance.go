// Package maintenance runs the periodic housekeeping of M1 inside the server
// process: partition creation and expiry, and the deletion of expired sessions
// and idempotency keys (SPEC-001 §3.7, §3.8). M2 moves these tasks to the
// maintenance.* job kinds of the scheduler (OQ-M1-16).
//
//	r, err := maintenance.New(maintenance.Options{Locks: appPool, Metrics: reg, Logger: log, Tasks: tasks})
//	err = r.Start(ctx) // runs every task now, then every hour
//	defer r.Stop(ctx)
//
// Each task runs under its own session advisory lock. When another server
// instance holds the lock, this instance skips the task until the next tick,
// so two instances never run the same task at the same time. A failing task is
// logged and counted in onm_maintenance_failures_total{task}; it never stops
// the other tasks or the loop.
package maintenance

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
)

const (
	// DefaultInterval is the time between two runs (SPEC-001 §3.8: hourly).
	DefaultInterval = time.Hour
	// DefaultTimeout bounds one task.
	DefaultTimeout = 10 * time.Minute

	lockPrefix = "onm-maintenance:"
)

// Task is one unit of housekeeping. Run returns the number of rows (or
// partitions) it changed.
type Task struct {
	Name string
	Run  func(ctx context.Context, now time.Time) (int64, error)
}

// Options configure a Runner.
type Options struct {
	// Locks is the pool the advisory locks are taken on. One connection is
	// held while a task runs; the task itself uses its own pool.
	Locks   *pgxpool.Pool
	Metrics *metrics.Registry
	Logger  *slog.Logger
	Tasks   []Task

	// Interval is the time between runs; zero means DefaultInterval.
	Interval time.Duration
	// Timeout bounds each task; zero means DefaultTimeout.
	Timeout time.Duration
	// Now and NewTicker replace the clock in tests.
	Now       func() time.Time
	NewTicker func(time.Duration) (<-chan time.Time, func())
}

// Result reports one task of one run.
type Result struct {
	Task     string
	Rows     int64
	Skipped  bool // another instance held the lock
	Duration time.Duration
	Err      error
}

// Runner runs the tasks once at start and then on every tick.
type Runner struct {
	locks     *pgxpool.Pool
	log       *slog.Logger
	tasks     []Task
	interval  time.Duration
	timeout   time.Duration
	now       func() time.Time
	newTicker func(time.Duration) (<-chan time.Time, func())

	failures *prometheus.CounterVec
	duration *prometheus.HistogramVec
	rows     *prometheus.CounterVec

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// New checks the options and registers the metrics. Call it once per
// metrics registry.
func New(o Options) (*Runner, error) {
	if o.Locks == nil || o.Metrics == nil || o.Logger == nil {
		return nil, errors.New("maintenance: a lock pool, a metrics registry and a logger are required")
	}
	seen := make(map[string]bool, len(o.Tasks))
	for _, t := range o.Tasks {
		if t.Name == "" || t.Run == nil || strings.ContainsAny(t.Name, " \t\n") {
			return nil, fmt.Errorf("maintenance: invalid task %q", t.Name)
		}
		if seen[t.Name] {
			return nil, fmt.Errorf("maintenance: duplicate task %q", t.Name)
		}
		seen[t.Name] = true
	}
	if o.Interval < 0 || o.Timeout < 0 {
		return nil, errors.New("maintenance: negative interval or timeout")
	}
	if o.Interval == 0 {
		o.Interval = DefaultInterval
	}
	if o.Timeout == 0 {
		o.Timeout = DefaultTimeout
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.NewTicker == nil {
		o.NewTicker = func(d time.Duration) (<-chan time.Time, func()) {
			t := time.NewTicker(d)
			return t.C, t.Stop
		}
	}
	failures, err := o.Metrics.NewCounterVec(metrics.Opts{Name: "onm_maintenance_failures_total", Help: "Maintenance task runs that failed.", Labels: []string{"task"}})
	if err != nil {
		return nil, err
	}
	duration, err := o.Metrics.NewHistogramVec(metrics.Opts{Name: "onm_maintenance_duration_seconds", Help: "Duration of maintenance task runs.", Labels: []string{"task"}})
	if err != nil {
		return nil, err
	}
	rows, err := o.Metrics.NewCounterVec(metrics.Opts{Name: "onm_maintenance_rows_total", Help: "Rows or partitions changed by maintenance tasks.", Labels: []string{"task"}})
	if err != nil {
		return nil, err
	}
	for _, t := range o.Tasks {
		failures.WithLabelValues(t.Name)
		rows.WithLabelValues(t.Name)
	}
	return &Runner{
		locks: o.Locks, log: o.Logger, tasks: o.Tasks, interval: o.Interval, timeout: o.Timeout,
		now: o.Now, newTicker: o.NewTicker, failures: failures, duration: duration, rows: rows,
	}, nil
}

// Start runs every task once in the background and then again on every tick
// until Stop is called or ctx ends. It does not wait for the first run.
func (r *Runner) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done != nil {
		return errors.New("maintenance: already started")
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	ticks, stop := r.newTicker(r.interval)
	r.cancel, r.done = cancel, make(chan struct{})
	go func(done chan struct{}) {
		defer close(done)
		defer stop()
		r.RunOnce(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticks:
				r.RunOnce(ctx)
			}
		}
	}(r.done)
	return nil
}

// Stop ends the loop and waits for a running task to return, or for ctx.
func (r *Runner) Stop(ctx context.Context) error {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.mu.Unlock()
	if done == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("maintenance: stop: %w", ctx.Err())
	}
}

// RunOnce runs every task in order and returns what each did.
func (r *Runner) RunOnce(ctx context.Context) []Result {
	results := make([]Result, 0, len(r.tasks))
	for _, t := range r.tasks {
		if ctx.Err() != nil {
			break
		}
		results = append(results, r.run(ctx, t))
	}
	return results
}

func (r *Runner) run(ctx context.Context, t Task) (res Result) {
	res.Task = t.Name
	start := time.Now()
	defer func() {
		res.Duration = time.Since(start)
		switch {
		case res.Err != nil:
			r.failures.WithLabelValues(t.Name).Inc()
			r.log.ErrorContext(ctx, "maintenance task failed", "task", t.Name, "duration_ms", res.Duration.Milliseconds(), "rows", res.Rows, "error", res.Err)
		case res.Skipped:
			r.log.DebugContext(ctx, "maintenance task skipped: another instance holds its lock", "task", t.Name)
			return
		default:
			r.log.InfoContext(ctx, "maintenance task done", "task", t.Name, "duration_ms", res.Duration.Milliseconds(), "rows", res.Rows)
		}
		r.duration.WithLabelValues(t.Name).Observe(res.Duration.Seconds())
		r.rows.WithLabelValues(t.Name).Add(float64(res.Rows))
	}()
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	conn, err := r.locks.Acquire(ctx)
	if err != nil {
		res.Err = fmt.Errorf("acquire lock connection: %w", err)
		return res
	}
	key := LockKey(t.Name)
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&locked); err != nil {
		conn.Release()
		res.Err = fmt.Errorf("take lock: %w", err)
		return res
	}
	if !locked {
		conn.Release()
		res.Skipped = true
		return res
	}
	defer func() {
		// A lock that cannot be released must not go back to the pool with
		// the connection: close the connection, which releases it.
		unlock, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer done()
		var released bool
		if err := conn.QueryRow(unlock, "SELECT pg_advisory_unlock($1)", key).Scan(&released); err != nil || !released {
			_ = conn.Hijack().Close(unlock)
			return
		}
		conn.Release()
	}()

	res.Rows, res.Err = safeRun(ctx, t, r.now())
	return res
}

// safeRun turns a panic of a task into an error, so that one task cannot stop
// the others or the server.
func safeRun(ctx context.Context, t Task, now time.Time) (rows int64, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return t.Run(ctx, now)
}

// LockKey is the advisory lock key of a task: the FNV-1a hash of
// "onm-maintenance:" and its name.
func LockKey(task string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(lockPrefix + task))
	return int64(h.Sum64()) //nolint:gosec // a lock key, any bit pattern is fine
}
