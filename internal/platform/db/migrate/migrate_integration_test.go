//go:build integration

package migrate_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func file(body string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(body)} }

func count(t *testing.T, pool *pgxpool.Pool, sql string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(testContext(t), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// AC-15: from empty, then a no-op.
func TestApplyFromEmptyAndAgain(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	want, err := migrate.Load(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	o := migrate.Options{Env: "prod", Logf: t.Logf}
	got, err := migrate.Up(ctx, d.Admin, migrations.FS, o)
	if err != nil || len(got) != len(want) {
		t.Fatalf("first run applied %v, error %v; want %d migrations", got, err, len(want))
	}
	got, err = migrate.Up(ctx, d.Admin, migrations.FS, o)
	if err != nil || len(got) != 0 {
		t.Fatalf("second run applied %v, error %v; want nothing", got, err)
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM onm.schema_migration"); n != len(want) {
		t.Errorf("ledger has %d rows, want %d", n, len(want))
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM pg_extension WHERE extname IN ('citext', 'btree_gist', 'pg_trgm')"); n != 3 {
		t.Errorf("%d of 3 extensions installed", n)
	}
	if n := count(t, d.Admin, misowned); n != 0 {
		t.Errorf("%d tables have an unexpected owner", n)
	}
}

// misowned counts the tables of schema onm with an unexpected owner: all belong
// to onm_owner, except that partitioned parents and partitions may have been
// handed to onm_maint.
const misowned = `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = 'onm' AND c.relkind IN ('r', 'p')
	AND pg_get_userbyid(c.relowner) <> 'onm_owner'
	AND NOT (pg_get_userbyid(c.relowner) = 'onm_maint' AND (c.relkind = 'p' OR c.relispartition))`

// later returns the embedded migrations plus extra ones, with version numbers
// that no real migration reaches. It stands for the migrations of later cards.
func later(t *testing.T, extra fstest.MapFS) fstest.MapFS {
	t.Helper()
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		data, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		extra[name] = &fstest.MapFile{Data: data}
	}
	return extra
}

// The ownership rule must still hold once a later migration hands a partitioned
// parent to onm_maint, and must still catch an ordinary table given away.
func TestOwnershipWithLaterMigrations(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	fsys := later(t, fstest.MapFS{"9001_zz_partitioned.sql": file(`-- +migrate Up
CREATE TABLE zz_audit (at timestamptz NOT NULL) PARTITION BY RANGE (at);
CREATE TABLE zz_audit_p202601 PARTITION OF zz_audit FOR VALUES FROM ('2026-01-01') TO ('2026-02-01');
ALTER TABLE zz_audit OWNER TO onm_maint;
ALTER TABLE zz_audit_p202601 OWNER TO onm_maint;`)})
	if _, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{Env: "prod"}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d.Admin, misowned); n != 0 {
		t.Errorf("%d tables have an unexpected owner", n)
	}
	fsys["9002_zz_given_away.sql"] = file("-- +migrate Up\nCREATE TABLE zz_plain (id int);\nALTER TABLE zz_plain OWNER TO onm_maint;")
	if _, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{Env: "prod"}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d.Admin, misowned); n != 1 {
		t.Errorf("%d tables have an unexpected owner, want the plain one", n)
	}
}

// A NoTransaction statement that fails can leave a partial result; the error
// says so, and the run works after cleaning up.
func TestFailedNoTransaction(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	fsys := fstest.MapFS{
		"0001_t_a.sql":     file("-- +migrate Up\nCREATE TABLE onm.a (n int);\nINSERT INTO onm.a VALUES (1), (1);"),
		"0002_t_index.sql": file("-- +migrate NoTransaction\n-- +migrate Up\nCREATE UNIQUE INDEX CONCURRENTLY ux_a__n ON onm.a (n);"),
	}
	got, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{})
	if err == nil || len(got) != 1 || !strings.Contains(err.Error(), "remove any partial result") {
		t.Fatalf("applied %v, error %v; want 0001 and a failure with a recovery hint", got, err)
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM onm.schema_migration"); n != 1 {
		t.Errorf("ledger has %d rows, want 1", n)
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM pg_index WHERE NOT indisvalid AND indexrelid = 'onm.ux_a__n'::regclass"); n != 1 {
		t.Error("expected the invalid index that the hint is about")
	}
	for _, sql := range []string{"DROP INDEX onm.ux_a__n", "DELETE FROM onm.a"} {
		if _, err := d.Admin.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if got, err = migrate.Up(ctx, d.Admin, fsys, migrate.Options{}); err != nil || len(got) != 1 {
		t.Fatalf("retry applied %v, error %v", got, err)
	}
}

// The statement succeeds but its ledger row cannot be written.
func TestUnrecordedNoTransaction(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	got, err := migrate.Up(ctx, d.Admin, fstest.MapFS{
		"0001_t_a.sql":     file("-- +migrate Up\nCREATE TABLE onm.a (n int);"),
		"0002_t_break.sql": file("-- +migrate NoTransaction\n-- +migrate Up\nALTER TABLE onm.schema_migration ADD CONSTRAINT zz_stop CHECK (version < 2);"),
	}, migrate.Options{})
	if err == nil || len(got) != 1 || !strings.Contains(err.Error(), "succeeded but was not recorded") {
		t.Fatalf("applied %v, error %v; want 0001 and an unrecorded 0002", got, err)
	}
}

// Deployment creates the roles first and migrates as onm_owner, which is not a
// superuser (CARD-M1-46).
func TestApplyAsProvisionedOwner(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	if _, err := migrate.Up(ctx, d.Owner, migrations.FS, migrate.Options{Env: "prod"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.App.Exec(ctx, "INSERT INTO onm.setting (key, value) VALUES ('a', '1')"); err != nil {
		t.Errorf("app cannot use the migrated table: %v", err)
	}
}

// AC-15: a changed applied migration stops the run before anything is applied.
func TestChecksumGuard(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	fsys := fstest.MapFS{"0001_t_a.sql": file("-- +migrate Up\nCREATE TABLE onm.a (id int);")}
	if _, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{}); err != nil {
		t.Fatal(err)
	}
	fsys["0001_t_a.sql"] = file("-- +migrate Up\nCREATE TABLE onm.a (id bigint);")
	fsys["0002_t_b.sql"] = file("-- +migrate Up\nCREATE TABLE onm.b (id int);")
	for _, env := range []string{"prod", "dev"} {
		_, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{Env: env})
		if !errors.Is(err, migrate.ErrChecksumMismatch) || !strings.Contains(err.Error(), "0001_t_a") {
			t.Fatalf("env %s: error = %v, want a checksum mismatch naming the file", env, err)
		}
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM pg_tables WHERE schemaname = 'onm' AND tablename = 'b'"); n != 0 {
		t.Error("a later migration was applied despite the mismatch")
	}
}

// OQ-M1-08.
func TestOutOfOrder(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	fsys := fstest.MapFS{"0003_t_c.sql": file("-- +migrate Up\nCREATE TABLE onm.c (id int);")}
	if _, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{}); err != nil {
		t.Fatal(err)
	}
	fsys["0002_t_b.sql"] = file("-- +migrate Up\nCREATE TABLE onm.b (id int);")
	if _, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{Env: "prod"}); !errors.Is(err, migrate.ErrOutOfOrder) {
		t.Fatalf("prod: error = %v, want ErrOutOfOrder", err)
	}
	got, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{Env: "dev"})
	if err != nil || len(got) != 1 || got[0].Version != 2 {
		t.Fatalf("dev: applied %v, error %v", got, err)
	}
}

func TestFailedMigrationLeavesNothing(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	got, err := migrate.Up(ctx, d.Admin, fstest.MapFS{
		"0001_t_a.sql": file("-- +migrate Up\nCREATE TABLE onm.a (id int);"),
		"0002_t_b.sql": file("-- +migrate Up\nCREATE TABLE onm.b (id int);\nSELECT 1/0;"),
	}, migrate.Options{})
	if err == nil || len(got) != 1 {
		t.Fatalf("applied %v, error %v; want 0001 and a failure", got, err)
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM pg_tables WHERE schemaname = 'onm' AND tablename = 'b'"); n != 0 {
		t.Error("the failed migration left its table behind")
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM onm.schema_migration"); n != 1 {
		t.Errorf("ledger has %d rows, want 1", n)
	}
}

// Two runners at once: each migration runs exactly once. The NoTransaction
// file would deadlock if the second runner blocked inside pg_advisory_lock.
func TestConcurrentRunners(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	fsys := fstest.MapFS{
		"0001_t_log.sql":   file("-- +migrate Up\nCREATE TABLE onm.log (n int);\nSELECT pg_sleep(1);\nINSERT INTO onm.log VALUES (1);"),
		"0002_t_index.sql": file("-- +migrate NoTransaction\n-- +migrate Up\nCREATE INDEX CONCURRENTLY ix_log__n ON onm.log (n);"),
	}
	var wg sync.WaitGroup
	applied := make([]int, 2)
	errs := make([]error, 2)
	for i := range applied {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{})
			applied[i], errs[i] = len(got), err
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if applied[0]+applied[1] != 2 {
		t.Errorf("runners applied %v migrations, want 2 in total", applied)
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM onm.log"); n != 1 {
		t.Errorf("0001 ran %d times", n)
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM pg_index WHERE indisvalid AND indexrelid = 'onm.ix_log__n'::regclass"); n != 1 {
		t.Error("the concurrent index is missing or invalid")
	}
}

// A runner waits while the advisory lock is held elsewhere.
func TestAdvisoryLockExcludes(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	holder, err := d.Admin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	if _, err := holder.Exec(ctx, "SELECT pg_advisory_lock($1)", migrate.LockKey); err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"0001_t_a.sql": file("-- +migrate Up\nCREATE TABLE onm.a (id int);")}

	short, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err := migrate.Up(short, d.Admin, fsys, migrate.Options{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want a deadline while waiting for the lock", err)
	}

	done := make(chan error, 1)
	waiting := make(chan struct{})
	var once sync.Once
	go func() {
		_, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{Logf: func(format string, _ ...any) {
			if strings.HasPrefix(format, "waiting") {
				once.Do(func() { close(waiting) })
			}
		}})
		done <- err
	}()
	select {
	case <-waiting:
	case err := <-done:
		t.Fatalf("the runner did not wait: %v", err)
	}
	select {
	case err := <-done:
		t.Fatalf("the runner finished while the lock was held: %v", err)
	case <-time.After(time.Second):
	}
	if _, err := holder.Exec(ctx, "SELECT pg_advisory_unlock($1)", migrate.LockKey); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestDown(t *testing.T) {
	// Only 0001 is used: down sections are optional in later files. The second
	// Up runs against a database that onm_owner already owns.
	ctx, d := testContext(t), testdb.NewEmpty(t)
	const name = "0001_platform_init.sql"
	data, err := migrations.FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{name: &fstest.MapFile{Data: data}}
	o := migrate.Options{Env: "test", Logf: t.Logf}
	if _, err := migrate.Up(ctx, d.Admin, fsys, o); err != nil {
		t.Fatal(err)
	}
	if _, err := migrate.Down(ctx, d.Admin, fsys, 1, migrate.Options{Env: "prod"}); !errors.Is(err, migrate.ErrDownNotAllowed) {
		t.Fatalf("prod: error = %v, want ErrDownNotAllowed", err)
	}
	got, err := migrate.Down(ctx, d.Admin, fsys, 1, o)
	if err != nil || len(got) != 1 {
		t.Fatalf("reverted %v, error %v", got, err)
	}
	if n := count(t, d.Admin, "SELECT count(*) FROM pg_tables WHERE schemaname = 'onm'"); n != 1 {
		t.Errorf("%d tables left, want the ledger only", n)
	}
	if got, err = migrate.Up(ctx, d.Admin, fsys, o); err != nil || len(got) != 1 {
		t.Fatalf("re-applied %v, error %v", got, err)
	}
}
