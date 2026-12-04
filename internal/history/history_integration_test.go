//go:build integration

package history_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/history"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(testContext(t), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func scalar[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := pool.QueryRow(testContext(t), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

const countRecords = "SELECT count(*) FROM onm.change_record"

func manager(t *testing.T, d *testdb.DB) *partman.Manager {
	t.Helper()
	reg, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	m, err := partman.New(d.Maint, reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := history.RegisterPartitions(m); err != nil {
		t.Fatal(err)
	}
	return m
}

// setup returns a database with partitions around now and a fake entity table,
// which stands for the inventory tables of M2.
func setup(t *testing.T, now time.Time) (*testdb.DB, *partman.Manager, uuid.UUID) {
	t.Helper()
	d := testdb.New(t)
	m := manager(t, d)
	if _, err := m.EnsurePartitions(testContext(t), now); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	exec(t, d.Owner, "CREATE TABLE onm.zz_device (id uuid PRIMARY KEY, os_version text NOT NULL)")
	exec(t, d.App, "INSERT INTO onm.zz_device VALUES ($1, '17.6.4')", id)
	return d, m, id
}

// upgrade is a repository write: it changes the fake entity and records that
// through the same transaction.
func upgrade(ctx context.Context, tx pgx.Tx, entity uuid.UUID, c history.Change) error {
	if _, err := tx.Exec(ctx, "UPDATE onm.zz_device SET os_version = '17.9.1' WHERE id = $1", entity); err != nil {
		return err
	}
	c.EntityType, c.EntityID, c.Op = "device", entity, history.OpUpdate
	c.Changes = map[string]history.Diff{"os_version": {Old: "17.6.4", New: "17.9.1"}}
	return history.NewRecorder().Record(ctx, tx, c)
}

func osVersion(t *testing.T, d *testdb.DB, id uuid.UUID) string {
	t.Helper()
	return scalar[string](t, d.App, "SELECT os_version FROM onm.zz_device WHERE id = $1", id)
}

// AC-10 mechanism: exactly one record per change, committed with it.
func TestRecordOncePerChange(t *testing.T) {
	ctx := testContext(t)
	d, _, entity := setup(t, time.Now())
	site, cause, run, collector := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	var started time.Time
	err := pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT now()").Scan(&started); err != nil {
			return err
		}
		if err := upgrade(ctx, tx, entity, history.Change{
			SiteID: site, CauseType: history.CauseObservation,
			CauseID: &cause, JobRunID: &run, CollectorID: &collector,
		}); err != nil {
			return err
		}
		// Not visible outside the transaction before the commit.
		if n := scalar[int](t, d.App, countRecords); n != 0 {
			t.Errorf("%d records visible before the commit", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, d.App, countRecords); n != 1 {
		t.Fatalf("%d records, want 1", n)
	}
	var (
		id, gotSite, gotEntity, gotCause, gotRun, gotCollector uuid.UUID
		at                                                     time.Time
		entityType, op, causeType                              string
		same                                                   bool
	)
	err = d.App.QueryRow(ctx, `SELECT id, changed_at, site_id, entity_type, entity_id, op, cause_type, cause_id, job_run_id, collector_id,
		changes = '{"os_version": ["17.6.4", "17.9.1"]}'::jsonb FROM onm.change_record`).
		Scan(&id, &at, &gotSite, &entityType, &gotEntity, &op, &causeType, &gotCause, &gotRun, &gotCollector, &same)
	if err != nil {
		t.Fatal(err)
	}
	if id.Version() != 7 || !at.Equal(started) {
		t.Errorf("id version %d, changed_at %s; want 7 and the transaction time %s", id.Version(), at, started)
	}
	if gotSite != site || gotEntity != entity || gotCause != cause || gotRun != run || gotCollector != collector {
		t.Error("an id was not stored as given")
	}
	if entityType != "device" || op != "update" || causeType != "observation" || !same {
		t.Errorf("stored %s %s %s, changes equal: %t", entityType, op, causeType, same)
	}
	if v := osVersion(t, d, entity); v != "17.9.1" {
		t.Errorf("entity has version %s", v)
	}

	// Optional references stay NULL.
	err = pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
		return upgrade(ctx, tx, entity, history.Change{SiteID: site, CauseType: history.CauseSystem})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := scalar[int](t, d.App, countRecords+" WHERE cause_id IS NULL AND job_run_id IS NULL AND collector_id IS NULL"); n != 1 {
		t.Errorf("%d records without references, want 1", n)
	}
	if n := scalar[int](t, d.App, countRecords); n != 2 {
		t.Errorf("%d records after two changes", n)
	}
}

// AC-10 mechanism: a rolled-back transaction leaves neither change nor record.
func TestRollbackLeavesNothing(t *testing.T) {
	ctx := testContext(t)
	d, _, entity := setup(t, time.Now())
	c := history.Change{SiteID: uuid.New(), CauseType: history.CauseUser}
	later := errors.New("the repository fails after recording")
	err := pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
		if err := upgrade(ctx, tx, entity, c); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, countRecords).Scan(&n); err != nil || n != 1 {
			t.Errorf("inside the transaction: %d records, %v", n, err)
		}
		return later
	})
	if !errors.Is(err, later) {
		t.Fatal(err)
	}
	if n, v := scalar[int](t, d.App, countRecords), osVersion(t, d, entity); n != 0 || v != "17.6.4" {
		t.Errorf("after rollback: %d records, version %s", n, v)
	}
}

// Without a partition the record cannot be written, and the change fails with it.
func TestMissingPartitionFailsTheChange(t *testing.T) {
	ctx := testContext(t)
	d, _, entity := setup(t, time.Now())
	err := pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
		return upgrade(ctx, tx, entity, history.Change{
			SiteID: uuid.New(), CauseType: history.CauseSystem, ChangedAt: time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC),
		})
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("error = %v, want no partition (23514)", err)
	}
	if n, v := scalar[int](t, d.App, countRecords), osVersion(t, d, entity); n != 0 || v != "17.6.4" {
		t.Errorf("after the failure: %d records, version %s", n, v)
	}
}

func TestPartitionRoutingAcrossMonths(t *testing.T) {
	ctx := testContext(t)
	d, _, entity := setup(t, time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC))
	east := time.FixedZone("UTC+7", 7*3600)
	times := []time.Time{
		time.Date(2026, 12, 31, 23, 59, 59, 999999000, time.UTC),
		time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		// Already January at the site, still December in UTC.
		time.Date(2027, 1, 1, 6, 0, 0, 0, east),
	}
	err := pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
		for _, at := range times {
			if err := upgrade(ctx, tx, entity, history.Change{SiteID: uuid.New(), CauseType: history.CauseSystem, ChangedAt: at}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := d.App.Query(ctx, "SELECT tableoid::regclass::text FROM onm.change_record ORDER BY changed_at")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	// Ordered by instant: 31 December 23:00 UTC, 23:59:59, 1 January 00:00.
	want := []string{"change_record_p202612", "change_record_p202612", "change_record_p202701"}
	if !slices.Equal(got, want) {
		t.Errorf("partitions: got %v, want %v", got, want)
	}
}

func partitions(t *testing.T, d *testdb.DB) []string {
	t.Helper()
	rows, err := d.Admin.Query(testContext(t), `SELECT c.relname::text FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = 'onm.change_record'::regclass ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// SPEC-001 §3.7: monthly partitions, two ahead, kept 13 months.
func TestRetention(t *testing.T) {
	ctx := testContext(t)
	d := testdb.New(t)
	if got := partitions(t, d); len(got) != 0 {
		t.Fatalf("the migration created partitions: %v", got)
	}
	m := manager(t, d)
	if _, err := m.EnsurePartitions(ctx, time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	res, err := m.DropExpired(ctx, time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Dropped) != 1 || res.Dropped[0].Name != "change_record_p202501" {
		t.Errorf("dropped %v, want January 2025 only", res.Dropped)
	}
	want := []string{"change_record_p202502", "change_record_p202503"}
	if got := partitions(t, d); !slices.Equal(got, want) {
		t.Errorf("partitions: got %v, want %v", got, want)
	}
}

func TestOwnerAndGrants(t *testing.T) {
	ctx, now := testContext(t), time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	d, _, _ := setup(t, now)
	// onm_app may add and read records; this is the one to protect.
	err := pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
		return history.NewRecorder().Record(ctx, tx, history.Change{
			SiteID: uuid.New(), EntityType: "device", EntityID: uuid.New(),
			Op: history.OpCreate, CauseType: history.CauseSystem, ChangedAt: now,
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := scalar[string](t, d.Admin, "SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid = 'onm.change_record'::regclass")
	if owner != "onm_maint" {
		t.Errorf("owner %s, want onm_maint (ADR-018)", owner)
	}
	for _, sql := range []string{
		"CREATE TABLE onm.change_record_p199901 PARTITION OF onm.change_record FOR VALUES FROM ('1999-01-01') TO ('1999-02-01')",
		"ALTER TABLE onm.change_record ADD COLUMN x int",
		"DROP TABLE onm.change_record",
		"TRUNCATE onm.change_record",
		"UPDATE onm.change_record SET op = 'delete'",
		"DELETE FROM onm.change_record",
		"UPDATE onm.change_record_p202612 SET op = 'delete'",
		"DELETE FROM onm.change_record_p202612",
	} {
		_, err := d.App.Exec(ctx, sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s: error = %v, want insufficient privilege", sql, err)
		}
	}
	if n := scalar[int](t, d.App, countRecords+" WHERE op = 'create'"); n != 1 {
		t.Errorf("%d unchanged records, want 1", n)
	}
}

// The CHECK constraints hold for writers that do not use the recorder.
func TestChecks(t *testing.T) {
	d, _, _ := setup(t, time.Now())
	for name, values := range map[string]string{
		"ck_change_record__op":         "'upsert', 'system'",
		"ck_change_record__cause_type": "'update', 'plugin'",
	} {
		_, err := d.App.Exec(testContext(t), `INSERT INTO onm.change_record (id, changed_at, site_id, entity_type, entity_id, op, cause_type, changes)
			VALUES (onm.uuid_v7(), now(), onm.uuid_v7(), 'device', onm.uuid_v7(), `+values+`, '{}')`)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != name {
			t.Errorf("error = %v, want %s", err, name)
		}
	}
	// Every operation and cause of the Go constants is accepted.
	ops := []history.Op{
		history.OpCreate, history.OpUpdate, history.OpDelete, history.OpRestore, history.OpAbsent, history.OpMerge,
		history.OpSplit, history.OpReplace, history.OpRelocate, history.OpPromote, history.OpDemote, history.OpUndo,
	}
	causes := []history.CauseType{
		history.CauseObservation, history.CauseUser, history.CauseReconciler, history.CauseSystem, history.CauseRetention,
	}
	ctx := testContext(t)
	err := pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
		for i, op := range ops {
			if err := history.NewRecorder().Record(ctx, tx, history.Change{
				SiteID: uuid.New(), EntityType: "device", EntityID: uuid.New(), Op: op, CauseType: causes[i%len(causes)],
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// OQ-M1-08: how 0007 behaves while the numbers before it are still unused. It
// needs 0001 only. A database that has it accepts an earlier migration merged
// afterwards in dev and test, and refuses it in production.
func TestOutOfOrder(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	fsys := fstest.MapFS{}
	for _, name := range []string{"0001_platform_init.sql", "0007_history_change_record.sql"} {
		data, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		fsys[name] = &fstest.MapFile{Data: data}
	}
	got, err := migrate.Up(ctx, d.Owner, fsys, migrate.Options{Env: "prod"})
	if err != nil || len(got) != 2 {
		t.Fatalf("0001 and 0007 from empty: applied %v, error %v", got, err)
	}
	fsys["0002_zz_later.sql"] = &fstest.MapFile{Data: []byte("-- +migrate Up\nCREATE TABLE zz_later (id int);")}
	if _, err := migrate.Up(ctx, d.Owner, fsys, migrate.Options{Env: "prod"}); !errors.Is(err, migrate.ErrOutOfOrder) {
		t.Fatalf("prod: error = %v, want ErrOutOfOrder", err)
	}
	got, err = migrate.Up(ctx, d.Owner, fsys, migrate.Options{Env: "dev"})
	if err != nil || len(got) != 1 || got[0].Version != 2 {
		t.Fatalf("dev: applied %v, error %v", got, err)
	}

	// Down and up again, leaving the other migrations alone.
	delete(fsys, "0002_zz_later.sql")
	o := migrate.Options{Env: "test"}
	if got, err = migrate.Down(ctx, d.Owner, fsys, 1, o); err != nil || len(got) != 1 || got[0].Version != 7 {
		t.Fatalf("down: reverted %v, error %v", got, err)
	}
	if scalar[bool](t, d.Admin, "SELECT to_regclass('onm.change_record') IS NOT NULL") {
		t.Error("change_record survived the down migration")
	}
	if got, err = migrate.Up(ctx, d.Owner, fsys, o); err != nil || len(got) != 1 {
		t.Fatalf("up again: applied %v, error %v", got, err)
	}
}
