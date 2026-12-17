// Package store is the PostgreSQL repository of the scheduler: the job_run
// queue of migration 0006 (SPEC-001 §3.6, §4.5, ADR-004).
//
// Times come from the database clock (now()), so workers on hosts with skewed
// clocks agree on leases and run_after.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/scheduler"
)

// deleteBatch bounds one retention DELETE (SPEC-001 §3.7).
const deleteBatch = 5000

// leaseExpiredError is the error recorded on a run whose lease passed.
const leaseExpiredError = "lease expired before the worker finished"

// Store works on one pool: the application pool for queue operations, the
// maintenance pool for DeleteFinished (ADR-018).
type Store struct{ pool *pgxpool.Pool }

// New returns a store on pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool} }

const columns = `id, job_id, site_id, collector_id, kind, status, priority, run_after, attempt,
	max_attempts, lease_owner, lease_expires_at, started_at, finished_at, params, progress, stats,
	error, requested_by, correlation_id, dedupe_key, cancel_requested_at, created_at, updated_at`

func scan(row pgx.CollectableRow) (scheduler.Run, error) { return scanWith(row) }

// scanWith scans a run and then extra trailing columns.
func scanWith(row pgx.CollectableRow, extra ...any) (scheduler.Run, error) {
	var r scheduler.Run
	var kind, status string
	var params, progress, stats []byte
	dest := []any{&r.ID, &r.JobID, &r.SiteID, &r.CollectorID, &kind, &status, &r.Priority, &r.RunAfter,
		&r.Attempt, &r.MaxAttempts, &r.LeaseOwner, &r.LeaseExpiresAt, &r.StartedAt, &r.FinishedAt,
		&params, &progress, &stats, &r.Error, &r.RequestedBy, &r.CorrelationID, &r.DedupeKey,
		&r.CancelRequestedAt, &r.CreatedAt, &r.UpdatedAt}
	err := row.Scan(append(dest, extra...)...)
	r.Kind, r.Status = scheduler.Kind(kind), scheduler.Status(status)
	r.Params, r.Progress, r.Stats = params, progress, stats
	return r, err
}

func one(rows pgx.Rows, err error) (scheduler.Run, error) {
	if err != nil {
		return scheduler.Run{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scan)
}

func wrap(err error) error { return fmt.Errorf("scheduler store: %w", err) }

// Enqueue inserts a queued run. It returns scheduler.ErrDuplicate when a queued
// or running run has the same dedupe key, scheduler.ErrSecretInParams when the
// parameters contain a secret, and scheduler.ErrSiteMismatch when the collector
// or the job definition is not at the run's site.
func (s *Store) Enqueue(ctx context.Context, n scheduler.NewRun) (scheduler.Run, error) {
	n, err := n.Normalize()
	if err != nil {
		return scheduler.Run{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return scheduler.Run{}, wrap(err)
	}
	var runAfter *time.Time
	if !n.RunAfter.IsZero() {
		runAfter = &n.RunAfter
	}
	// The run is inserted only when its collector, and its job definition if
	// any, are at its site (SPEC-001 §3.4).
	r, err := one(s.pool.Query(ctx, `INSERT INTO onm.job_run (id, job_id, site_id, collector_id, kind, status,
		priority, run_after, max_attempts, params, requested_by, correlation_id, dedupe_key)
		SELECT $1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::text, 'queued', $6::smallint, coalesce($7::timestamptz, now()),
			$8::smallint, $9::jsonb, $10::uuid, $11::text, $12::text
		WHERE EXISTS (SELECT 1 FROM onm.collector c WHERE c.id = $4 AND c.site_id = $3)
			AND ($2::uuid IS NULL OR EXISTS (SELECT 1 FROM onm.job j WHERE j.id = $2 AND j.site_id = $3))
		RETURNING `+columns,
		id, n.JobID, n.SiteID, n.CollectorID, string(n.Kind), n.Priority, runAfter, n.MaxAttempts,
		[]byte(n.Params), n.RequestedBy, n.CorrelationID, n.DedupeKey))
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "ux_job_run__dedupe_key" {
		return scheduler.Run{}, scheduler.ErrDuplicate
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduler.Run{}, scheduler.ErrSiteMismatch
	}
	if err != nil {
		return scheduler.Run{}, wrap(err)
	}
	return r, nil
}

// Get returns a run, or scheduler.ErrNotFound.
func (s *Store) Get(ctx context.Context, id uuid.UUID) (scheduler.Run, error) {
	r, err := one(s.pool.Query(ctx, `SELECT `+columns+` FROM onm.job_run WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduler.Run{}, scheduler.ErrNotFound
	}
	if err != nil {
		return scheduler.Run{}, wrap(err)
	}
	return r, nil
}

// Dequeue takes the next queued run of the collector whose run_after has come,
// lowest priority value first, marks it running under owner's lease and counts
// the attempt. Concurrent workers skip each other's rows (FOR UPDATE SKIP
// LOCKED), so no run is taken twice. ok is false when nothing is due.
func (s *Store) Dequeue(ctx context.Context, collectorID uuid.UUID, owner string, lease time.Duration) (run scheduler.Run, ok bool, err error) {
	if owner == "" || lease <= 0 {
		return scheduler.Run{}, false, errors.New("scheduler store: dequeue needs an owner and a positive lease")
	}
	r, err := one(s.pool.Query(ctx, `UPDATE onm.job_run SET status = 'running', attempt = attempt + 1,
			lease_owner = $2, lease_expires_at = now() + $3::interval,
			started_at = coalesce(started_at, now()), updated_at = now()
		WHERE id = (SELECT id FROM onm.job_run
			WHERE status = 'queued' AND collector_id = $1 AND run_after <= now()
			ORDER BY priority, run_after
			LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+columns, collectorID, owner, lease))
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduler.Run{}, false, nil
	}
	if err != nil {
		return scheduler.Run{}, false, wrap(err)
	}
	return r, true, nil
}

// Heartbeat renews owner's lease on a running run and reports whether a cancel
// has been requested. It returns scheduler.ErrLeaseLost when the run is no
// longer running under a live lease of owner; the worker must then stop.
func (s *Store) Heartbeat(ctx context.Context, id uuid.UUID, owner string, lease time.Duration) (cancelRequested bool, err error) {
	err = s.pool.QueryRow(ctx, `UPDATE onm.job_run SET lease_expires_at = now() + $3::interval, updated_at = now()
		WHERE id = $1 AND status = 'running' AND lease_owner = $2 AND lease_expires_at > now()
		RETURNING cancel_requested_at IS NOT NULL`, id, owner, lease).Scan(&cancelRequested)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, scheduler.ErrLeaseLost
	}
	if err != nil {
		return false, wrap(err)
	}
	return cancelRequested, nil
}

// Progress stores the progress object of a running run held by owner.
func (s *Store) Progress(ctx context.Context, id uuid.UUID, owner string, progress json.RawMessage) error {
	tag, err := s.pool.Exec(ctx, `UPDATE onm.job_run SET progress = $3, updated_at = now()
		WHERE id = $1 AND status = 'running' AND lease_owner = $2 AND lease_expires_at > now()`,
		id, owner, []byte(progress))
	if err != nil {
		return wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return scheduler.ErrLeaseLost
	}
	return nil
}

// Finish ends a running run held by owner with a final status. errText is
// redacted and cut (scheduler.ErrorText); empty means no error. It returns
// scheduler.ErrLeaseLost when owner no longer holds the run.
func (s *Store) Finish(ctx context.Context, id uuid.UUID, owner string, status scheduler.Status, stats json.RawMessage, errText string) error {
	if !status.Final() {
		return fmt.Errorf("scheduler store: %q is not a final status", status)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE onm.job_run SET status = $3, stats = coalesce($4, stats),
			error = $5, finished_at = now(), lease_owner = NULL, lease_expires_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'running' AND lease_owner = $2 AND lease_expires_at > now()`,
		id, owner, string(status), nullJSON(stats), errorValue(errText))
	if err != nil {
		return wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return scheduler.ErrLeaseLost
	}
	return nil
}

// Fail records a failed attempt of a running run held by owner. While attempts
// remain and no cancel was requested, the run goes back to the queue with
// run_after pushed back by backoff and retried is true; otherwise it ends as
// failed (or cancelled, when a cancel was requested).
func (s *Store) Fail(ctx context.Context, id uuid.UUID, owner, errText string, backoff time.Duration) (retried bool, err error) {
	if backoff < 0 {
		backoff = 0
	}
	var status string
	err = s.pool.QueryRow(ctx, `UPDATE onm.job_run SET
			status = CASE WHEN cancel_requested_at IS NOT NULL THEN 'cancelled'
				WHEN attempt < max_attempts THEN 'queued' ELSE 'failed' END,
			run_after = CASE WHEN cancel_requested_at IS NULL AND attempt < max_attempts
				THEN now() + $4::interval ELSE run_after END,
			finished_at = CASE WHEN cancel_requested_at IS NULL AND attempt < max_attempts
				THEN NULL ELSE now() END,
			error = $3, lease_owner = NULL, lease_expires_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'running' AND lease_owner = $2 AND lease_expires_at > now()
		RETURNING status`, id, owner, errorValue(errText), backoff).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, scheduler.ErrLeaseLost
	}
	if err != nil {
		return false, wrap(err)
	}
	return status == string(scheduler.StatusQueued), nil
}

// RequeueExpired returns running runs whose lease has passed to the queue, so a
// crashed worker's run is picked up again. A run that has used all its
// attempts ends as timed_out, and one with a cancel request as cancelled. It
// returns how many runs it changed.
func (s *Store) RequeueExpired(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE onm.job_run SET
			status = CASE WHEN cancel_requested_at IS NOT NULL THEN 'cancelled'
				WHEN attempt < max_attempts THEN 'queued' ELSE 'timed_out' END,
			finished_at = CASE WHEN cancel_requested_at IS NULL AND attempt < max_attempts
				THEN NULL ELSE now() END,
			error = $1, lease_owner = NULL, lease_expires_at = NULL, updated_at = now()
		WHERE id = ANY(ARRAY(SELECT id FROM onm.job_run
			WHERE status = 'running' AND lease_expires_at <= now()
			FOR UPDATE SKIP LOCKED))`, leaseExpiredError)
	if err != nil {
		return 0, wrap(err)
	}
	return tag.RowsAffected(), nil
}

// RequestCancel asks for a run to stop (SEC-033). A queued run is cancelled at
// once; a running run gets cancel_requested_at, which its worker sees on its
// next Heartbeat or IsCancelRequested. It returns the run's status after the
// request, scheduler.ErrFinished for a run that has already ended and
// scheduler.ErrNotFound for an unknown run.
func (s *Store) RequestCancel(ctx context.Context, id uuid.UUID) (scheduler.Status, error) {
	return requestCancel(ctx, s.pool, id)
}

// RequestCancelTx is RequestCancel inside the caller's transaction, so an
// audit record written in tx commits with the request.
func (s *Store) RequestCancelTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (scheduler.Status, error) {
	return requestCancel(ctx, tx, id)
}

// querier is a pool or a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func requestCancel(ctx context.Context, q querier, id uuid.UUID) (scheduler.Status, error) {
	var status string
	err := q.QueryRow(ctx, `UPDATE onm.job_run SET
			cancel_requested_at = coalesce(cancel_requested_at, now()),
			status = CASE WHEN status = 'queued' THEN 'cancelled' ELSE status END,
			finished_at = CASE WHEN status = 'queued' THEN now() ELSE finished_at END,
			updated_at = now()
		WHERE id = $1 AND status IN ('queued', 'running')
		RETURNING status`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM onm.job_run WHERE id = $1)`, id).Scan(&exists); err != nil {
			return "", wrap(err)
		}
		if !exists {
			return "", scheduler.ErrNotFound
		}
		return "", scheduler.ErrFinished
	}
	if err != nil {
		return "", wrap(err)
	}
	return scheduler.Status(status), nil
}

// InTx runs fn in a transaction on the store's pool and commits when fn
// returns nil.
func (s *Store) InTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, fn)
}

// IsCancelRequested reports whether a cancel has been requested for the run.
func (s *Store) IsCancelRequested(ctx context.Context, id uuid.UUID) (bool, error) {
	var requested bool
	err := s.pool.QueryRow(ctx, `SELECT cancel_requested_at IS NOT NULL FROM onm.job_run WHERE id = $1`, id).Scan(&requested)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, scheduler.ErrNotFound
	}
	if err != nil {
		return false, wrap(err)
	}
	return requested, nil
}

// DeleteFinished deletes, in batches of 5000, the runs that finished more than
// scheduler.Retention before now and returns how many. Run it on the
// maintenance pool (ADR-018).
func (s *Store) DeleteFinished(ctx context.Context, now time.Time) (int64, error) {
	if now.IsZero() {
		return 0, errors.New("scheduler store: retention needs the current time")
	}
	cutoff := now.Add(-scheduler.Retention)
	var total int64
	for {
		tag, err := s.pool.Exec(ctx, `DELETE FROM onm.job_run WHERE id = ANY(ARRAY(
			SELECT id FROM onm.job_run WHERE finished_at IS NOT NULL AND finished_at < $1 LIMIT $2))`,
			cutoff, deleteBatch)
		n := tag.RowsAffected()
		total += n
		if err != nil {
			return total, wrap(err)
		}
		if n < deleteBatch {
			return total, nil
		}
	}
}

func errorValue(s string) *string {
	if s == "" {
		return nil
	}
	v := scheduler.ErrorText(s)
	return &v
}

func nullJSON(b json.RawMessage) []byte {
	if len(b) == 0 {
		return nil
	}
	return b
}
