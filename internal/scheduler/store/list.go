package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/scheduler"
)

// sortKey is a list order: the SQL expression of the key, its text form for a
// cursor and the cast that reads a cursor value back.
type sortKey struct {
	expr, text, cast string
}

var jobSorts = map[string]sortKey{
	"":                      {"j.name", "j.name", "text"},
	scheduler.SortName:      {"j.name", "j.name", "text"},
	scheduler.SortKind:      {"j.kind", "j.kind", "text"},
	scheduler.SortCreatedAt: {"j.created_at", "to_char(j.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"')", "timestamptz"},
}

// A run without a start or finish time sorts as -infinity: first ascending,
// last descending.
var runSorts = map[string]sortKey{
	"":                       timeKey("r.created_at"),
	scheduler.SortCreatedAt:  timeKey("r.created_at"),
	scheduler.SortStartedAt:  timeKey("r.started_at"),
	scheduler.SortFinishedAt: timeKey("r.finished_at"),
}

func timeKey(col string) sortKey {
	expr := "coalesce(" + col + ", '-infinity'::timestamptz)"
	return sortKey{expr, "CASE WHEN " + col + " IS NULL THEN '-infinity' ELSE to_char(" + col +
		" AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"') END", "timestamptz"}
}

// filter collects WHERE conditions and their arguments.
type filter struct {
	where []string
	args  []any
}

func (f *filter) arg(v any) string {
	f.args = append(f.args, v)
	return "$" + strconv.Itoa(len(f.args))
}

func (f *filter) add(cond string) { f.where = append(f.where, cond) }

// page adds the keyset condition and returns ORDER BY and LIMIT.
func (f *filter) page(k sortKey, id string, desc bool, after *scheduler.Cursor, limit int) (string, error) {
	dir, op := "ASC", ">"
	if desc {
		dir, op = "DESC", "<"
	}
	if after != nil {
		if k.cast == "timestamptz" && after.Value != "-infinity" {
			if _, err := time.Parse(time.RFC3339Nano, after.Value); err != nil {
				return "", errors.New("scheduler store: invalid cursor")
			}
		}
		f.add(fmt.Sprintf("(%s, %s) %s (%s::%s, %s::uuid)", k.expr, id, op, f.arg(after.Value), k.cast, f.arg(after.ID)))
	}
	if limit <= 0 {
		return "", errors.New("scheduler store: a list needs a positive limit")
	}
	return fmt.Sprintf(" ORDER BY %s %s, %s %s LIMIT %s", k.expr, dir, id, dir, f.arg(limit)), nil
}

func (f *filter) sql() string {
	if len(f.where) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(f.where, " AND ")
}

func texts[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

const jobColumns = `j.id, j.site_id, j.kind, j.name, j.target_type, j.target_id, j.schedule,
	extract(epoch FROM j."interval")::bigint, j.enabled, extract(epoch FROM j.timeout)::bigint, j.max_attempts,
	j.created_by, j.created_at, j.updated_at, last.id, last.status, last.started_at, last.finished_at`

// The newest run of each definition.
const lastRun = ` LEFT JOIN LATERAL (SELECT r.id, r.status, r.started_at, r.finished_at FROM onm.job_run r
	WHERE r.job_id = j.id ORDER BY r.created_at DESC, r.id DESC LIMIT 1) last ON true`

func scanJob(row pgx.CollectableRow) (scheduler.Job, error) { return scanJobWith(row) }

func scanJobWith(row pgx.CollectableRow, extra ...any) (scheduler.Job, error) {
	var j scheduler.Job
	var kind string
	var interval *int64
	var timeout int64
	var lastID *uuid.UUID
	var lastStatus *string
	var lastStarted, lastFinished *time.Time
	dest := []any{&j.ID, &j.SiteID, &kind, &j.Name, &j.TargetType, &j.TargetID, &j.Schedule, &interval,
		&j.Enabled, &timeout, &j.MaxAttempts, &j.CreatedBy, &j.CreatedAt, &j.UpdatedAt,
		&lastID, &lastStatus, &lastStarted, &lastFinished}
	err := row.Scan(append(dest, extra...)...)
	j.Kind, j.Timeout = scheduler.Kind(kind), time.Duration(timeout)*time.Second
	if interval != nil {
		d := time.Duration(*interval) * time.Second
		j.Interval = &d
	}
	if lastID != nil && lastStatus != nil {
		j.LastRun = &scheduler.RunSummary{ID: *lastID, Status: scheduler.Status(*lastStatus), StartedAt: lastStarted, FinishedAt: lastFinished}
	}
	return j, err
}

// ListJobs returns the active job definitions that q selects, with the sort
// value of each for the next cursor.
func (s *Store) ListJobs(ctx context.Context, q scheduler.JobQuery) ([]scheduler.Job, []string, error) {
	k, ok := jobSorts[q.Sort]
	if !ok {
		return nil, nil, fmt.Errorf("scheduler store: unknown sort %q", q.Sort)
	}
	var f filter
	f.add("j.deleted_at IS NULL")
	if q.SiteID != nil {
		f.add("j.site_id = " + f.arg(*q.SiteID))
	}
	if len(q.Kinds) > 0 {
		f.add("j.kind = ANY(" + f.arg(texts(q.Kinds)) + "::text[])")
	}
	if q.Enabled != nil {
		f.add("j.enabled = " + f.arg(*q.Enabled))
	}
	tail, err := f.page(k, "j.id", q.Desc, q.After, q.Limit)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+jobColumns+`, `+k.text+` FROM onm.job j`+lastRun+f.sql()+tail, f.args...)
	if err != nil {
		return nil, nil, wrap(err)
	}
	var keys []string
	jobs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (scheduler.Job, error) {
		var key string
		j, err := scanJobWith(row, &key)
		keys = append(keys, key)
		return j, err
	})
	if err != nil {
		return nil, nil, wrap(err)
	}
	return jobs, keys, nil
}

// GetJob returns an active job definition, or scheduler.ErrJobNotFound.
func (s *Store) GetJob(ctx context.Context, id uuid.UUID) (scheduler.Job, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+jobColumns+` FROM onm.job j`+lastRun+` WHERE j.id = $1 AND j.deleted_at IS NULL`, id)
	if err != nil {
		return scheduler.Job{}, wrap(err)
	}
	j, err := pgx.CollectExactlyOneRow(rows, scanJob)
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduler.Job{}, scheduler.ErrJobNotFound
	}
	if err != nil {
		return scheduler.Job{}, wrap(err)
	}
	return j, nil
}

// ListRuns returns the runs that q selects, with the sort value of each for
// the next cursor.
func (s *Store) ListRuns(ctx context.Context, q scheduler.RunQuery) ([]scheduler.Run, []string, error) {
	k, ok := runSorts[q.Sort]
	if !ok {
		return nil, nil, fmt.Errorf("scheduler store: unknown sort %q", q.Sort)
	}
	var f filter
	if q.SiteID != nil {
		f.add("r.site_id = " + f.arg(*q.SiteID))
	}
	if q.JobID != nil {
		f.add("r.job_id = " + f.arg(*q.JobID))
	}
	if len(q.Kinds) > 0 {
		f.add("r.kind = ANY(" + f.arg(texts(q.Kinds)) + "::text[])")
	}
	if len(q.Statuses) > 0 {
		f.add("r.status = ANY(" + f.arg(texts(q.Statuses)) + "::text[])")
	}
	if q.Since != nil {
		f.add("r.created_at >= " + f.arg(*q.Since))
	}
	if q.Until != nil {
		f.add("r.created_at < " + f.arg(*q.Until))
	}
	tail, err := f.page(k, "r.id", q.Desc, q.After, q.Limit)
	if err != nil {
		return nil, nil, err
	}
	cols := "r." + strings.ReplaceAll(strings.Join(strings.Fields(columns), " "), ", ", ", r.")
	rows, err := s.pool.Query(ctx, `SELECT `+cols+`, `+k.text+` FROM onm.job_run r`+f.sql()+tail, f.args...)
	if err != nil {
		return nil, nil, wrap(err)
	}
	var keys []string
	runs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (scheduler.Run, error) {
		var key string
		r, err := scanWith(row, &key)
		keys = append(keys, key)
		return r, err
	})
	if err != nil {
		return nil, nil, wrap(err)
	}
	return runs, keys, nil
}

// SiteInUse reports whether the site still has an active job definition or a
// queued or running run. It is the scheduler's inventory/store.SiteUse.
func SiteInUse(ctx context.Context, tx pgx.Tx, siteID uuid.UUID) (bool, error) {
	var used bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM onm.job WHERE site_id = $1 AND deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM onm.job_run WHERE site_id = $1 AND status IN ('queued', 'running'))`, siteID).Scan(&used)
	if err != nil {
		return false, wrap(err)
	}
	return used, nil
}
