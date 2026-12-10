// Package partman creates and drops the time partitions of the partitioned
// tables in schema onm (SPEC-001 §3.8, ADR-018).
//
//	m, err := partman.New(maintPool, registry) // the onm_maint pool
//	err = m.Register("change_record", partman.Monthly, 0, partman.Retention{Months: 13}, nil)
//	created, err := m.EnsurePartitions(ctx, now)
//	result, err := m.DropExpired(ctx, now)
//
// A parent has a timestamptz range key, is owned by onm_maint (its migration
// runs ALTER TABLE ... OWNER TO onm_maint) and has no default partition.
// Partitions are named <parent>_pYYYYMMDD or <parent>_pYYYYMM and cover UTC
// days or months. Tables with any other name are never touched.
//
// Every change runs in its own transaction under one advisory lock, so several
// server instances may call the manager at the same time. The manager has no
// clock and no loop of its own: the caller passes the time.
package partman

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
)

// LockKey is the advisory lock held while a partition is created or dropped
// ("onmpart" in ASCII).
const LockKey int64 = 0x6f6e6d70617274

const (
	schema = "onm"
	// lockTimeout bounds the wait for table locks. Creating or dropping a
	// partition locks the parent exclusively, and a waiting request for that
	// lock holds up every later reader and writer: better to give up and retry
	// on the next run.
	lockTimeout = "5s"
	maxName     = 63 // PostgreSQL identifier length
	maxAhead    = 366
)

var (
	// ErrNotExpired is returned for a drop of a partition still in retention.
	ErrNotExpired          = errors.New("partman: partition has not expired")
	errRetentionNotReached = errors.New("partman: current policy retains partition")
	// ErrNoParent is returned when a registered parent is not a partitioned
	// table in schema onm.
	ErrNoParent = errors.New("partman: no such partitioned table")
	// ErrBounds is returned for a partition whose range is not the one its
	// name stands for. It is not dropped.
	ErrBounds = errors.New("partman: partition range does not match its name")

	errVetoed = errors.New("vetoed")
	errGone   = errors.New("gone")

	identRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// SafeToDrop is asked before an expired partition is dropped; false or an error
// keeps it. It runs inside the transaction that drops the partition, holding
// the manager's lock: what it writes through tx (for example the audit anchor,
// SEC-042) is committed if and only if the drop is. It must not wait for the
// parent or for the manager through another connection, and must not commit or
// roll back tx. Anything to be kept after a veto belongs outside tx.
type SafeToDrop func(ctx context.Context, tx pgx.Tx, p Partition) (bool, error)

// RetentionSource reads the current retention in the transaction that may
// drop a partition. An error keeps the partition and stops work on its parent.
// The source must bypass process caches and synchronize with concurrent policy
// writers if policy updates must take effect before the drop commits.
type RetentionSource func(ctx context.Context, tx pgx.Tx) (Retention, error)

type parent struct {
	name      string
	strategy  Strategy
	ahead     int
	retention Retention
	source    RetentionSource
	safe      SafeToDrop
}

// expected returns the partitions that must exist at now: the current one and
// those ahead of it.
func (p parent) expected(now time.Time) []Partition {
	out := make([]Partition, 0, p.ahead+1)
	for i := 0; i <= p.ahead; i++ {
		out = append(out, p.strategy.partition(p.name, now, i))
	}
	return out
}

func (p parent) expired(part Partition, now time.Time) bool {
	return p.retention != Retention{} && !part.To.After(now) && !part.To.After(p.retention.cutoff(now))
}

// Manager maintains the partitions of the registered parents.
type Manager struct {
	pool  *pgxpool.Pool
	count *prometheus.GaugeVec
	drops *prometheus.CounterVec

	mu      sync.Mutex
	parents []parent
}

// New returns a manager working on the maintenance pool (db.NewMaintPool;
// SEC-041) and registers its metrics. Call it once per registry.
func New(maint *pgxpool.Pool, reg *metrics.Registry) (*Manager, error) {
	if maint == nil || reg == nil {
		return nil, errors.New("partman: a maintenance pool and a metrics registry are required")
	}
	count, err := reg.NewGaugeVec(metrics.Opts{Name: "onm_partition_count", Help: "Partitions attached to a partitioned table.", Labels: []string{"parent"}})
	if err != nil {
		return nil, err
	}
	drops, err := reg.NewCounterVec(metrics.Opts{Name: "onm_partition_drop_total", Help: "Expired partitions dropped.", Labels: []string{"parent"}})
	if err != nil {
		return nil, err
	}
	return &Manager{pool: maint, count: count, drops: drops}, nil
}

// Register adds a parent table of schema onm. ahead is the number of partitions
// kept ready after the current one; 0 means the default (3 days or 2 months).
// The zero retention keeps every partition. safe may be nil.
func (m *Manager) Register(name string, s Strategy, ahead int, r Retention, safe SafeToDrop) error {
	return m.register(name, s, ahead, r, nil, safe)
}

// RegisterWithRetentionSource registers a parent whose retention is read
// afresh for each candidate, under the partition manager lock.
func (m *Manager) RegisterWithRetentionSource(name string, s Strategy, ahead int, source RetentionSource, safe SafeToDrop) error {
	if source == nil {
		return fmt.Errorf("partman: %q: retention source is required", name)
	}
	return m.register(name, s, ahead, Retention{}, source, safe)
}

func (m *Manager) register(name string, s Strategy, ahead int, r Retention, source RetentionSource, safe SafeToDrop) error {
	if s != Daily && s != Monthly {
		return fmt.Errorf("partman: %q: unknown strategy %d", name, s)
	}
	if !identRE.MatchString(name) || len(name)+len("_p")+len(s.layout()) > maxName {
		return fmt.Errorf("partman: invalid table name %q", name)
	}
	if ahead < 0 || ahead > maxAhead {
		return fmt.Errorf("partman: %q: ahead out of range", name)
	}
	if !r.valid() {
		return fmt.Errorf("partman: %q: retention out of range", name)
	}
	if ahead == 0 {
		ahead = DefaultMonthlyAhead
		if s == Daily {
			ahead = DefaultDailyAhead
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if slices.ContainsFunc(m.parents, func(p parent) bool { return p.name == name }) {
		return fmt.Errorf("partman: %q is already registered", name)
	}
	m.parents = append(m.parents, parent{name: name, strategy: s, ahead: ahead, retention: r, source: source, safe: safe})
	m.drops.WithLabelValues(name)
	return nil
}

func (m *Manager) registered() []parent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.parents)
}

// EnsurePartitions creates the missing current and future partitions of every
// parent and returns those this call created. A failure does not stop the work
// on other partitions, except that a parent whose lock cannot be had is left
// for the next run; all errors are returned together. Past partitions are not
// back-filled.
func (m *Manager) EnsurePartitions(ctx context.Context, now time.Time) ([]Partition, error) {
	var created []Partition
	var errs []error
	for _, p := range m.registered() {
		have, err := m.refresh(ctx, p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, part := range p.expected(now) {
			if have[part.Name] == part.bound() {
				continue
			}
			ok, err := m.create(ctx, part)
			if err != nil {
				errs = append(errs, fmt.Errorf("partman: create %s: %w", part.Name, err))
				if lockNotAvailable(err) {
					break // the others would queue behind the same lock
				}
			} else if ok {
				created = append(created, part)
			}
		}
		if _, err := m.refresh(ctx, p); err != nil {
			errs = append(errs, err)
		}
	}
	return created, errors.Join(errs...)
}

func lockNotAvailable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "55P03"
}

// create makes part unless another instance did so in the meantime.
func (m *Manager) create(ctx context.Context, part Partition) (created bool, err error) {
	err = m.exclusive(ctx, func(tx pgx.Tx) error {
		have, err := list(ctx, tx, part.Parent)
		if err != nil || have[part.Name] == part.bound() {
			return err
		}
		// Names are validated by Register; the bounds are formatted times.
		_, err = tx.Exec(ctx, "CREATE TABLE "+quoted(part.Name)+" PARTITION OF "+quoted(part.Parent)+" "+part.bound())
		created = err == nil
		return err
	})
	return created && err == nil, err
}

// DropResult lists what DropExpired did.
type DropResult struct {
	Dropped []Partition
	// Deferred holds the partitions whose SafeToDrop said no.
	Deferred []Partition
}

// DropExpired drops the expired partitions of every parent, oldest first. A
// veto or an error stops the work on that parent, so that no gap appears in its
// history; other parents are still processed.
func (m *Manager) DropExpired(ctx context.Context, now time.Time) (DropResult, error) {
	var res DropResult
	var errs []error
	for _, p := range m.registered() {
		have, err := m.refresh(ctx, p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var expired []Partition
		for name := range have {
			if part, ok := p.strategy.parse(p.name, name); ok &&
				(p.expired(part, now) || (p.source != nil && !part.To.After(now))) {
				expired = append(expired, part)
			}
		}
		slices.SortFunc(expired, func(a, b Partition) int { return a.From.Compare(b.From) })
	oldestFirst:
		for _, part := range expired {
			switch err := m.drop(ctx, p, part, now); {
			case err == nil:
				m.drops.WithLabelValues(p.name).Inc()
				res.Dropped = append(res.Dropped, part)
			case errors.Is(err, errGone): // dropped by another instance
			case errors.Is(err, errRetentionNotReached):
				break oldestFirst
			case errors.Is(err, errVetoed):
				res.Deferred = append(res.Deferred, part)
				break oldestFirst
			default:
				errs = append(errs, fmt.Errorf("partman: drop %s: %w", part.Name, err))
				break oldestFirst
			}
		}
		if _, err := m.refresh(ctx, p); err != nil {
			errs = append(errs, err)
		}
	}
	return res, errors.Join(errs...)
}

// drop is the only place that drops a table. It checks everything again under
// the lock.
func (m *Manager) drop(ctx context.Context, p parent, part Partition, now time.Time) error {
	if part.To.After(now) || (p.source == nil && !p.expired(part, now)) {
		return ErrNotExpired
	}
	return m.exclusive(ctx, func(tx pgx.Tx) error {
		have, err := list(ctx, tx, p.name)
		if err != nil {
			return err
		}
		switch bound, ok := have[part.Name]; {
		case !ok:
			return errGone
		case bound != part.bound():
			return fmt.Errorf("%w: %s", ErrBounds, bound)
		}
		if p.source != nil {
			r, err := p.source(ctx, tx)
			if err != nil {
				return fmt.Errorf("read retention: %w", err)
			}
			if !r.valid() {
				return errors.New("retention out of range")
			}
			p.retention = r
			if !p.expired(part, now) {
				return errRetentionNotReached
			}
		}
		if p.safe != nil {
			ok, err := p.safe(ctx, tx, part)
			if err != nil {
				return fmt.Errorf("safety check: %w", err)
			}
			if !ok {
				return errVetoed
			}
		}
		_, err = tx.Exec(ctx, "DROP TABLE "+quoted(part.Name))
		return err
	})
}

// Check is the start-up check: it returns the current and future partitions
// that are missing. It changes nothing and refreshes onm_partition_count.
func (m *Manager) Check(ctx context.Context, now time.Time) ([]Partition, error) {
	var missing []Partition
	var errs []error
	for _, p := range m.registered() {
		have, err := m.refresh(ctx, p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, part := range p.expected(now) {
			if have[part.Name] != part.bound() {
				missing = append(missing, part)
			}
		}
	}
	return missing, errors.Join(errs...)
}

// refresh lists the partitions of p and sets its gauge.
func (m *Manager) refresh(ctx context.Context, p parent) (have map[string]string, err error) {
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		have, err = list(ctx, tx, p.name)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("partman: list %s: %w", p.name, err)
	}
	m.count.WithLabelValues(p.name).Set(float64(len(have)))
	return have, nil
}

// inTx runs fn in a transaction with the settings that bound() relies on. Read
// committed lets a transaction that waited for the lock see what its holder did.
func (m *Manager) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, m.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL TimeZone = 'UTC'; SET LOCAL DateStyle = 'ISO, YMD'"); err != nil {
			return err
		}
		return fn(tx)
	})
}

// exclusive is inTx under the advisory lock, which ends with the transaction.
func (m *Manager) exclusive(ctx context.Context, fn func(pgx.Tx) error) error {
	return m.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", LockKey); err != nil {
			return fmt.Errorf("lock: %w", err)
		}
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '"+lockTimeout+"'"); err != nil {
			return err
		}
		return fn(tx)
	})
}

const listSQL = `
SELECT c.relname::text, pg_get_expr(c.relpartbound, c.oid)
FROM pg_catalog.pg_class p
JOIN pg_catalog.pg_namespace n ON n.oid = p.relnamespace
LEFT JOIN pg_catalog.pg_inherits i ON i.inhparent = p.oid
LEFT JOIN pg_catalog.pg_class c ON c.oid = i.inhrelid AND c.relnamespace = p.relnamespace
WHERE n.nspname = $1 AND p.relname = $2 AND p.relkind = 'p'`

// list maps the name of every partition of parent to its range clause.
func list(ctx context.Context, tx pgx.Tx, parent string) (map[string]string, error) {
	rows, err := tx.Query(ctx, listSQL, schema, parent)
	if err != nil {
		return nil, err
	}
	found := false
	have := map[string]string{}
	var name, bound *string
	_, err = pgx.ForEachRow(rows, []any{&name, &bound}, func() error {
		found = true
		if name != nil && bound != nil {
			have[*name] = *bound
		}
		return nil
	})
	if err == nil && !found {
		err = fmt.Errorf("%w: %s.%s", ErrNoParent, schema, parent)
	}
	return have, err
}

func quoted(table string) string { return pgx.Identifier{schema, table}.Sanitize() }
