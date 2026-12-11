//go:build integration

package partman

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/anhtn1980/opennetmanager/internal/platform/db"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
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

// newParent does what a migration does for a partitioned parent (ADR-018).
func newParent(t *testing.T, d *testdb.DB, name string) {
	t.Helper()
	exec(t, d.Owner, "CREATE TABLE onm."+name+" (at timestamptz NOT NULL, v text NOT NULL) PARTITION BY RANGE (at);"+
		"ALTER TABLE onm."+name+" OWNER TO onm_maint")
}

func newManager(t *testing.T, pool *pgxpool.Pool) *Manager {
	t.Helper()
	reg, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(pool, reg)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func register(t *testing.T, m *Manager, name string, s Strategy, r Retention, safe SafeToDrop) {
	t.Helper()
	if err := m.Register(name, s, 0, r, safe); err != nil {
		t.Fatal(err)
	}
}

func ensure(t *testing.T, m *Manager, now time.Time) []Partition {
	t.Helper()
	created, err := m.EnsurePartitions(testContext(t), now)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

// partitions returns the names of the partitions of a table, in order.
func partitions(t *testing.T, d *testdb.DB, table string) []string {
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

func wantPartitions(t *testing.T, d *testdb.DB, table, dates string) {
	t.Helper()
	var want []string
	for _, s := range strings.Fields(dates) {
		want = append(want, table+"_p"+s)
	}
	if got := partitions(t, d, table); !slices.Equal(got, want) {
		t.Errorf("partitions of %s: got %v, want %v", table, got, want)
	}
}

func TestEnsureAcrossCalendar(t *testing.T) {
	d := testdb.New(t)
	newParent(t, d, "t_day")
	newParent(t, d, "t_month")
	m := newManager(t, d.Maint)
	register(t, m, "t_day", Daily, Retention{}, nil)
	register(t, m, "t_month", Monthly, Retention{}, nil)
	berlin := site(t, "Europe/Berlin")

	// The fake clock: a leap day, then the day after Berlin moved its clocks,
	// 00:30 local on 27 March, which is 22:30 UTC on the 26th.
	leap := utc(2028, 2, 28, 23)
	dst := time.Date(2028, 3, 27, 0, 30, 0, 0, berlin)
	missing, err := m.Check(testContext(t), leap)
	if err != nil || len(missing) != 7 {
		t.Fatalf("check before: %v, %v", names(missing), err)
	}
	for _, now := range []time.Time{leap, dst} {
		if got := len(ensure(t, m, now)); got == 0 {
			t.Fatalf("nothing created at %s", now)
		}
		if again := ensure(t, m, now); len(again) != 0 {
			t.Errorf("second run at %s created %v", now, names(again))
		}
		if missing, err := m.Check(testContext(t), now); err != nil || len(missing) != 0 {
			t.Errorf("check at %s: %v, %v", now, names(missing), err)
		}
	}
	wantPartitions(t, d, "t_day", "20280228 20280229 20280301 20280302 20280326 20280327 20280328 20280329")
	wantPartitions(t, d, "t_month", "202802 202803 202804 202805")
	if got := testutil.ToFloat64(m.count.WithLabelValues("t_day")); got != 8 {
		t.Errorf("onm_partition_count{t_day} = %v", got)
	}

	// onm_app writes through the parent; rows land by UTC day and month, also
	// when the client states a site-local time.
	for i, tc := range []struct {
		at         time.Time
		day, month string
	}{
		{utc(2028, 2, 29, 0), "t_day_p20280229", "t_month_p202802"},
		{time.Date(2028, 3, 1, 0, 59, 0, 0, berlin), "t_day_p20280229", "t_month_p202802"},
		{time.Date(2028, 3, 1, 1, 0, 0, 0, berlin), "t_day_p20280301", "t_month_p202803"},
		{time.Date(2028, 3, 26, 3, 30, 0, 0, berlin), "t_day_p20280326", "t_month_p202803"},
	} {
		for table, want := range map[string]string{"t_day": tc.day, "t_month": tc.month} {
			v := tc.at.String()
			exec(t, d.App, "INSERT INTO "+table+" (at, v) VALUES ($1, $2)", tc.at, v)
			var got string
			if err := d.App.QueryRow(testContext(t), "SELECT tableoid::regclass::text FROM "+table+" WHERE v = $1", v).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("row %d (%s) of %s is in %s, want %s", i, tc.at, table, got, want)
			}
		}
	}
	// No default partition: a row outside the prepared range fails loudly.
	if _, err := d.App.Exec(testContext(t), "INSERT INTO t_day (at, v) VALUES ($1, 'x')", utc(2029, 1, 1, 0)); err == nil {
		t.Error("an insert without a partition succeeded")
	}
}

// Two instances that both see the partitions missing create one set (AC-6).
func TestEnsureConcurrently(t *testing.T) {
	d := testdb.New(t)
	ctx := testContext(t)
	newParent(t, d, "t_day")
	second, err := db.NewMaintPool(ctx, d.MaintDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)

	blocker, err := d.Admin.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Release()
	if _, err := blocker.Exec(ctx, "SELECT pg_advisory_lock($1)", LockKey); err != nil {
		t.Fatal(err)
	}

	type result struct {
		created []Partition
		err     error
	}
	results := make(chan result, 2)
	for _, pool := range []*pgxpool.Pool{d.Maint, second} {
		m := newManager(t, pool)
		register(t, m, "t_day", Daily, Retention{}, nil)
		go func() {
			created, err := m.EnsurePartitions(ctx, utc(2027, 6, 30, 12))
			results <- result{created, err}
		}()
	}
	for waiting := 0; waiting < 2; time.Sleep(20 * time.Millisecond) {
		err := d.Admin.QueryRow(ctx, `SELECT count(*) FROM pg_locks l JOIN pg_database b ON b.oid = l.database
			WHERE b.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted`).Scan(&waiting)
		if err != nil {
			t.Fatalf("waiting for both instances: %v", err)
		}
	}
	if _, err := blocker.Exec(ctx, "SELECT pg_advisory_unlock($1)", LockKey); err != nil {
		t.Fatal(err)
	}

	var created []string
	for range 2 {
		r := <-results
		if r.err != nil {
			t.Error(r.err)
		}
		created = append(created, names(r.created)...)
	}
	slices.Sort(created)
	want := []string{"t_day_p20270630", "t_day_p20270701", "t_day_p20270702", "t_day_p20270703"}
	if !slices.Equal(created, want) || !slices.Equal(partitions(t, d, "t_day"), want) {
		t.Errorf("created %v, partitions %v", created, partitions(t, d, "t_day"))
	}
}

func TestDropExpired(t *testing.T) {
	d := testdb.New(t)
	ctx := testContext(t)
	newParent(t, d, "t_day")
	newParent(t, d, "t_keep")
	m := newManager(t, d.Maint)
	register(t, m, "t_day", Daily, Retention{Days: 2}, nil)
	register(t, m, "t_keep", Daily, Retention{}, nil)
	ensure(t, m, utc(2027, 2, 26, 0))
	now := utc(2027, 3, 3, 12) // cutoff: 1 March 12:00
	ensure(t, m, now)
	// A table the manager did not name is left alone, however old.
	exec(t, d.Maint, "CREATE TABLE onm.t_day_archive PARTITION OF onm.t_day FOR VALUES FROM ('2020-01-01+00') TO ('2020-02-01+00')")

	res, err := m.DropExpired(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"t_day_p20270226", "t_day_p20270227", "t_day_p20270228"}
	if !slices.Equal(names(res.Dropped), want) || len(res.Deferred) != 0 {
		t.Errorf("dropped %v, deferred %v", names(res.Dropped), names(res.Deferred))
	}
	left := []string{"t_day_archive", "t_day_p20270301", "t_day_p20270303", "t_day_p20270304", "t_day_p20270305", "t_day_p20270306"}
	if got := partitions(t, d, "t_day"); !slices.Equal(got, left) {
		t.Errorf("left %v", got)
	}
	if got := len(partitions(t, d, "t_keep")); got != 8 {
		t.Errorf("zero retention: %d partitions left", got)
	}
	if got := testutil.ToFloat64(m.drops.WithLabelValues("t_day")); got != 3 {
		t.Errorf("onm_partition_drop_total = %v", got)
	}
	if got := testutil.ToFloat64(m.count.WithLabelValues("t_day")); got != float64(len(left)) {
		t.Errorf("onm_partition_count = %v", got)
	}
	if res, err := m.DropExpired(ctx, now); err != nil || len(res.Dropped) != 0 {
		t.Errorf("second run: %v, %v", names(res.Dropped), err)
	}

	p := m.registered()[0]
	young := Daily.partition("t_day", utc(2027, 3, 1, 0), 0)
	if err := m.drop(ctx, p, young, now); !errors.Is(err, ErrNotExpired) {
		t.Errorf("drop of %s: %v", young.Name, err)
	}

	// A partition whose name claims an older range than it covers is kept.
	exec(t, d.Maint, "CREATE TABLE onm.t_day_p20200301 PARTITION OF onm.t_day FOR VALUES FROM ('2030-01-01+00') TO ('2030-01-02+00')")
	if res, err := m.DropExpired(ctx, now); !errors.Is(err, ErrBounds) || len(res.Dropped) != 0 {
		t.Errorf("mislabelled partition: %v, %v", names(res.Dropped), err)
	}
	if !slices.Contains(partitions(t, d, "t_day"), "t_day_p20200301") {
		t.Error("the mislabelled partition was dropped")
	}
}

func TestDropExpiredReadsCurrentRetention(t *testing.T) {
	d := testdb.New(t)
	ctx := testContext(t)
	newParent(t, d, "t_day")
	m := newManager(t, d.Maint)
	old := utc(2027, 2, 26, 0)
	now := utc(2027, 3, 3, 12)
	failed := errors.New("retention unavailable")
	var reads int
	if err := m.RegisterWithRetentionSource("t_day", Daily, 0, func(context.Context, pgx.Tx) (Retention, error) {
		reads++
		switch reads {
		case 1:
			return Retention{}, failed
		case 2:
			return Retention{Days: 2}, nil
		default:
			return Retention{Days: 30}, nil
		}
	}, nil); err != nil {
		t.Fatal(err)
	}
	ensure(t, m, old)
	ensure(t, m, now)

	if res, err := m.DropExpired(ctx, now); !errors.Is(err, failed) || len(res.Dropped) != 0 {
		t.Fatalf("unavailable policy: dropped %v, err %v", names(res.Dropped), err)
	}
	res, err := m.DropExpired(ctx, now)
	if err != nil || !slices.Equal(names(res.Dropped), []string{"t_day_p20270226"}) || reads != 3 {
		t.Fatalf("changed policy: dropped %v, reads %d, err %v", names(res.Dropped), reads, err)
	}
	if !slices.Contains(partitions(t, d, "t_day"), "t_day_p20270227") {
		t.Fatal("partition inside extended retention was dropped")
	}
}

func TestSafeToDrop(t *testing.T) {
	d := testdb.New(t)
	ctx := testContext(t)
	newParent(t, d, "t_audit")
	m := newManager(t, d.Maint)
	now := utc(2027, 4, 15, 0)

	var asked []string
	allow, failure := false, error(nil)
	// Like the audit anchor: write into the parent, then answer.
	register(t, m, "t_audit", Monthly, Retention{Months: 1}, func(ctx context.Context, tx pgx.Tx, p Partition) (bool, error) {
		asked = append(asked, p.Name)
		if _, err := tx.Exec(ctx, "INSERT INTO onm.t_audit (at, v) VALUES ($1, $2)", now, "anchor "+p.Name); err != nil {
			return false, err
		}
		return allow, failure
	})
	ensure(t, m, utc(2027, 1, 1, 0)) // January to March
	ensure(t, m, now)                // April to June; January and February expired
	anchors := func() (n int) {
		if err := d.App.QueryRow(ctx, "SELECT count(*) FROM t_audit").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	res, err := m.DropExpired(ctx, now)
	if err != nil || len(res.Dropped) != 0 || !slices.Equal(names(res.Deferred), []string{"t_audit_p202701"}) {
		t.Fatalf("veto: %+v, %v", res, err)
	}
	// A veto also protects the younger partitions and undoes the write.
	if !slices.Equal(asked, []string{"t_audit_p202701"}) || anchors() != 0 {
		t.Errorf("veto: asked %v, %d rows", asked, anchors())
	}

	allow, failure = true, errors.New("watermark unknown")
	if res, err := m.DropExpired(ctx, now); !errors.Is(err, failure) || len(res.Dropped) != 0 || anchors() != 0 {
		t.Errorf("error: %+v, %v, %d rows", res, err, anchors())
	}
	wantPartitions(t, d, "t_audit", "202701 202702 202703 202704 202705 202706")

	asked, failure = nil, nil
	res, err = m.DropExpired(ctx, now)
	want := []string{"t_audit_p202701", "t_audit_p202702"}
	if err != nil || !slices.Equal(names(res.Dropped), want) || !slices.Equal(asked, want) || anchors() != 2 {
		t.Errorf("allowed: %+v, %v, asked %v, %d rows", res, err, asked, anchors())
	}
	wantPartitions(t, d, "t_audit", "202703 202704 202705 202706")
}

func TestFailuresAreIsolated(t *testing.T) {
	d := testdb.New(t)
	ctx := testContext(t)
	newParent(t, d, "t_day")
	m := newManager(t, d.Maint)
	register(t, m, "t_missing", Daily, Retention{Days: 1}, nil)
	register(t, m, "t_day", Daily, Retention{Days: 1}, nil)
	now := utc(2027, 8, 1, 0)

	created, err := m.EnsurePartitions(ctx, now)
	if !errors.Is(err, ErrNoParent) || len(created) != 4 {
		t.Errorf("ensure: %v, %v", names(created), err)
	}
	res, err := m.DropExpired(ctx, utc(2027, 8, 4, 0))
	if !errors.Is(err, ErrNoParent) || len(res.Dropped) != 2 {
		t.Errorf("drop: %v, %v", names(res.Dropped), err)
	}

	// A role without the parent cannot create partitions (SEC-041).
	app := newManager(t, d.App)
	register(t, app, "t_day", Daily, Retention{}, nil)
	_, err = app.EnsurePartitions(ctx, utc(2028, 1, 1, 0))
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("ensure as onm_app: %v", err)
	}
}

// A long-running reader makes the manager give up instead of queueing every
// later query behind its exclusive lock.
func TestLockTimeout(t *testing.T) {
	d := testdb.New(t)
	ctx := testContext(t)
	newParent(t, d, "t_day")
	m := newManager(t, d.Maint)
	register(t, m, "t_day", Daily, Retention{}, nil)

	reader, err := d.App.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Rollback(context.Background()) }()
	if _, err := reader.Exec(ctx, "LOCK TABLE t_day IN ACCESS SHARE MODE"); err != nil {
		t.Fatal(err)
	}
	created, err := m.EnsurePartitions(ctx, utc(2027, 9, 1, 0))
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" || len(created) != 0 {
		t.Fatalf("under a reader: %v, %v", names(created), err)
	}
	if err := reader.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if got := len(ensure(t, m, utc(2027, 9, 1, 0))); got != 4 {
		t.Errorf("after the reader left: %d created", got)
	}
}
