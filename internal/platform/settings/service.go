package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrUnknownKey is returned for a key that is not registered and, by the API
	// view, for an internal key.
	ErrUnknownKey = errors.New("unknown setting")
	// ErrReadOnly is returned for a write to a key that may not be changed.
	ErrReadOnly = errors.New("setting is read-only")
)

// Entry is the current state of one setting.
type Entry struct {
	Name  string
	Value json.RawMessage
	// Default is nil for a generated key.
	Default json.RawMessage
	// Schema is the JSON schema of the value.
	Schema   json.RawMessage
	Writable bool
	Internal bool
	// UpdatedBy and UpdatedAt are nil while the table has no row. UpdatedBy is
	// also nil after a change without an actor.
	UpdatedBy *uuid.UUID
	UpdatedAt *time.Time
}

// row is a stored setting; a nil *row means that the table has none.
type row struct {
	value     []byte
	updatedBy *uuid.UUID
	updatedAt time.Time
}

// Service reads and writes settings. It caches rows in the process: a change
// made by another process is not seen until restart.
type Service struct {
	pool               *pgxpool.Pool
	audit              AuditSink
	registry           *Registry
	deploymentDefaults map[string]any

	// load serialises filling and invalidating the cache, so that a slow read
	// cannot put back a value that a write has just replaced.
	load  sync.Mutex
	mu    sync.RWMutex // guards cache, subs and next
	cache map[string]*row
	subs  map[int]func(name string)
	next  int
}

// Option adjusts a Service.
type Option func(*Service)

// WithRegistry replaces the default registry.
func WithRegistry(r *Registry) Option { return func(s *Service) { s.registry = r } }

func newService(pool *pgxpool.Pool, audit AuditSink, opts ...Option) *Service {
	s := &Service{
		pool: pool, audit: audit, registry: defaultRegistry,
		cache: map[string]*row{}, subs: map[int]func(string){},
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// New returns a service on the application pool and creates the generated
// settings, such as instance.id, that do not exist yet. Their creation is not
// audited.
func New(ctx context.Context, pool *pgxpool.Pool, audit AuditSink, opts ...Option) (*Service, error) {
	if pool == nil || audit == nil {
		return nil, errors.New("settings: a pool and an audit sink are required")
	}
	s := newService(pool, audit, opts...)
	if err := s.applyDeploymentDefaults(); err != nil {
		return nil, err
	}
	for _, d := range s.registry.all() {
		if d.generate == nil {
			continue
		}
		value, err := d.encode(d.generate())
		if err != nil {
			return nil, fmt.Errorf("settings: generate: %w", err)
		}
		// Of several processes starting at once, the first one wins.
		if _, err := pool.Exec(ctx, `INSERT INTO onm.setting (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO NOTHING`, d.Name, string(value)); err != nil {
			return nil, fmt.Errorf("settings: create %s: %w", d.Name, err)
		}
	}
	return s, nil
}

// Get returns a setting that is not internal.
func (s *Service) Get(ctx context.Context, name string) (Entry, error) {
	d, err := s.public(name)
	if err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, d)
}

// GetSystem returns any registered setting. It is for server code only.
func (s *Service) GetSystem(ctx context.Context, name string) (Entry, error) {
	d, err := s.definition(name)
	if err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, d)
}

// List returns the settings that are not internal, sorted by name.
func (s *Service) List(ctx context.Context) ([]Entry, error) {
	out := []Entry{}
	for _, d := range s.registry.all() {
		if d.Internal {
			continue
		}
		e, err := s.entry(ctx, d)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// Value decodes the current value of any registered setting into T. It is for
// server code only.
func Value[T any](ctx context.Context, s *Service, name string) (T, error) {
	var v T
	e, err := s.GetSystem(ctx, name)
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal(e.Value, &v); err != nil {
		return v, fmt.Errorf("setting %s: %w", name, err)
	}
	return v, nil
}

// Precondition inspects the state a write is about to replace, while other writes
// of the key wait. Its error aborts the write and is returned. Handlers use it
// to enforce If-Match.
type Precondition func(current Entry) error

// Set is the API write path: it changes a writable, non-internal setting. value
// is a Go value or a json.RawMessage; actor is the user, nil for none.
func (s *Service) Set(ctx context.Context, actor *uuid.UUID, name string, value any, conditions ...Precondition) (Entry, error) {
	d, err := s.public(name)
	if err != nil {
		return Entry{}, err
	}
	if !d.Writable {
		return Entry{}, fmt.Errorf("%w: %s", ErrReadOnly, name)
	}
	return s.set(ctx, actor, d, value, conditions)
}

// SetSystem changes any registered setting, internal ones included, except a
// generated one. It is for server code only.
func (s *Service) SetSystem(ctx context.Context, actor *uuid.UUID, name string, value any) (Entry, error) {
	d, err := s.definition(name)
	if err != nil {
		return Entry{}, err
	}
	return s.set(ctx, actor, d, value, nil)
}

func (s *Service) set(ctx context.Context, actor *uuid.UUID, d *definition, value any, conditions []Precondition) (Entry, error) {
	// Fail before taking a connection.
	if _, err := d.check(value); err != nil {
		return Entry{}, err
	}
	var e Entry
	err := s.Update(ctx, actor, func(tx *Tx) (err error) {
		e, err = tx.write(ctx, d, value, conditions)
		return err
	})
	if err != nil {
		// A precondition reads the database. If the cache is behind it, the
		// caller would otherwise be handed the same stale state again.
		if len(conditions) > 0 {
			s.invalidate([]string{d.Name})
		}
		return Entry{}, err
	}
	return e, nil
}

// check reports whether value may be written to the key and returns its JSON.
func (d *definition) check(value any) (json.RawMessage, error) {
	if d.generate != nil {
		return nil, fmt.Errorf("%w: %s", ErrReadOnly, d.Name)
	}
	return d.encode(value)
}

// Tx is a transaction in which settings change together with other data.
type Tx struct {
	// DB is for the caller's own statements. Do not commit or roll it back, and
	// do not roll back a savepoint that contains a Set.
	DB pgx.Tx

	s     *Service
	actor *uuid.UUID
	// changes are the writes so far, audited when all of them have succeeded.
	changes []AuditEvent
}

// Set is SetSystem inside the transaction.
func (t *Tx) Set(ctx context.Context, name string, value any) error {
	d, err := t.s.definition(name)
	if err != nil {
		return err
	}
	_, err = t.write(ctx, d, value, nil)
	return err
}

// Update runs fn in one transaction. If fn returns nil, the changed settings are
// audited and the transaction is committed; otherwise nothing is changed or
// audited. After the commit the cache is refreshed and subscribers are told.
// Inside fn, write settings through tx only. It is for server code only.
func (s *Service) Update(ctx context.Context, actor *uuid.UUID, fn func(tx *Tx) error) error {
	// Set explicitly: a write must see what was committed while it waited for
	// the lock of its key.
	db, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("settings: begin: %w", err)
	}
	// A no-op after a commit.
	defer func() { _ = db.Rollback(context.WithoutCancel(ctx)) }()
	tx := &Tx{DB: db, s: s, actor: actor}
	if err := fn(tx); err != nil {
		return err
	}
	// Audited last, so that a lock taken by the sink is never held while waiting
	// for the lock of a key.
	written := make([]string, 0, len(tx.changes))
	for _, e := range tx.changes {
		if err := s.audit.SettingChanged(ctx, db, e); err != nil {
			return fmt.Errorf("settings: write %s: audit: %w", e.Key, err)
		}
		written = append(written, e.Key)
	}
	err = db.Commit(ctx)
	// Also after a failed commit: its outcome may be unknown.
	s.invalidate(written)
	if err != nil {
		return fmt.Errorf("settings: commit: %w", err)
	}
	s.notify(written)
	return nil
}

func (t *Tx) write(ctx context.Context, d *definition, value any, conditions []Precondition) (Entry, error) {
	encoded, err := d.check(value)
	if err != nil {
		return Entry{}, err
	}
	fail := func(err error) (Entry, error) { return Entry{}, fmt.Errorf("settings: write %s: %w", d.Name, err) }
	// A row lock cannot cover a key that has no row yet.
	if _, err := t.DB.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('onm.setting/' || $1::text, 0))`, d.Name); err != nil {
		return fail(err)
	}
	old, err := query(ctx, t.DB, d.Name)
	if err != nil {
		return fail(err)
	}
	// The old value is not validated, so that a bad stored value can be replaced.
	current := d.entry(old)
	for _, condition := range conditions {
		if err := condition(current); err != nil {
			return Entry{}, err
		}
	}
	next := &row{value: encoded, updatedBy: t.actor}
	if err := t.DB.QueryRow(ctx, `INSERT INTO onm.setting (key, value, updated_by) VALUES ($1, $2, $3)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = clock_timestamp()
		RETURNING updated_at`, d.Name, string(encoded), t.actor).Scan(&next.updatedAt); err != nil {
		return fail(err)
	}
	t.changes = append(t.changes, AuditEvent{
		Action: ActionChanged, Key: d.Name, ActorUserID: t.actor,
		Before: summary(d.Name, current.Value), After: summary(d.Name, encoded),
	})
	return d.entry(next), nil
}

// Subscribe calls fn with the name of every setting this process changes, after
// the commit and on the goroutine of the writer. Calls can overlap and arrive
// out of order, so fn reads the current value. The returned function ends the
// subscription.
func (s *Service) Subscribe(fn func(name string)) (cancel func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.next
	s.next++
	s.subs[id] = fn
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.subs, id)
	}
}

func (s *Service) notify(names []string) {
	s.mu.RLock()
	subs := slices.Collect(maps.Values(s.subs))
	s.mu.RUnlock()
	for _, name := range names {
		for _, fn := range subs {
			fn(name)
		}
	}
}

func (s *Service) definition(name string) (*definition, error) {
	d, ok := s.registry.lookup(name)
	if !ok {
		// The name is caller input and is not repeated.
		return nil, ErrUnknownKey
	}
	return d, nil
}

// public is definition for the API view.
func (s *Service) public(name string) (*definition, error) {
	d, err := s.definition(name)
	if err == nil && d.Internal {
		return nil, ErrUnknownKey
	}
	return d, err
}

// entry returns the validated current state of a key.
func (s *Service) entry(ctx context.Context, d *definition) (Entry, error) {
	r, err := s.row(ctx, d.Name)
	if err != nil {
		return Entry{}, fmt.Errorf("settings: read %s: %w", d.Name, err)
	}
	if r == nil && d.generate != nil {
		return Entry{}, fmt.Errorf("settings: %s has not been created", d.Name)
	}
	e := d.entry(r)
	// A stored value that does not fit is an error, not silently the default:
	// for setup.completed the default would be the less safe answer.
	if e.Value, err = d.encode(e.Value); err != nil {
		return Entry{}, fmt.Errorf("settings: stored value: %w", err)
	}
	return e, nil
}

// entry builds a copy that the caller may keep and change.
func (d *definition) entry(r *row) Entry {
	e := Entry{
		Name: d.Name, Value: slices.Clone(d.defaultJSON), Default: slices.Clone(d.defaultJSON),
		Schema: slices.Clone(d.schemaJSON), Writable: d.Writable, Internal: d.Internal,
	}
	if r != nil {
		at := r.updatedAt.UTC()
		e.Value, e.UpdatedAt = slices.Clone(json.RawMessage(r.value)), &at
		if r.updatedBy != nil {
			by := *r.updatedBy
			e.UpdatedBy = &by
		}
	}
	return e
}

func (s *Service) cached(name string) (*row, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.cache[name]
	return r, ok
}

func (s *Service) row(ctx context.Context, name string) (*row, error) {
	if r, ok := s.cached(name); ok {
		return r, nil
	}
	s.load.Lock()
	defer s.load.Unlock()
	if r, ok := s.cached(name); ok {
		return r, nil
	}
	r, err := query(ctx, s.pool, name)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache[name] = r
	return r, nil
}

func (s *Service) invalidate(names []string) {
	s.load.Lock()
	defer s.load.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range names {
		delete(s.cache, name)
	}
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func query(ctx context.Context, q querier, name string) (*row, error) {
	r := &row{}
	err := q.QueryRow(ctx, `SELECT value, updated_by, updated_at FROM onm.setting WHERE key = $1`, name).
		Scan(&r.value, &r.updatedBy, &r.updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}
