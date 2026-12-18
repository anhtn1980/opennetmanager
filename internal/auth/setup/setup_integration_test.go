//go:build integration

package setup

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/auth/password"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

// settingsAudit binds settings changes to the audit writer as the wiring
// does. The transaction type is inferred from Writer.WriteTx, so this package
// stays free of database driver imports (module rule R5).
type settingsAudit[T any] struct {
	write func(context.Context, T, ...audit.Record) error
}

func (s settingsAudit[T]) SettingChanged(ctx context.Context, tx T, e settings.AuditEvent) error {
	return s.write(ctx, tx, audit.Record{ActorType: "system", Action: e.Action, TargetType: "setting", Outcome: "success"})
}

func auditFor[T any](write func(context.Context, T, ...audit.Record) error) settingsAudit[T] {
	return settingsAudit[T]{write}
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type env struct {
	t        *testing.T
	db       *testdb.DB
	settings *settings.Service
	store    *store.Store
	hasher   *password.Hasher
	writer   *audit.Writer
	console  *bytes.Buffer
	clock    *clock
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := t.Context()
	db := testdb.New(t)
	registry, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	partitions, err := partman.New(db.Maint, registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.RegisterPartitions(partitions); err != nil {
		t.Fatal(err)
	}
	if _, err := partitions.EnsurePartitions(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	writer := audit.NewWriter(db.App)
	svc, err := settings.New(ctx, db.App, auditFor(writer.WriteTx))
	if err != nil {
		t.Fatal(err)
	}
	hasher, err := password.NewHasher(password.DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, db: db, settings: svc, store: store.New(db.App), hasher: hasher, writer: writer,
		console: &bytes.Buffer{}, clock: &clock{now: time.Now()}}
}

// service is a new process of the server on the same database.
func (e *env) service() *Service {
	e.t.Helper()
	s, err := New(Options{Settings: e.settings, Store: e.store, Hasher: e.hasher, Audit: e.writer, Console: e.console, Now: e.clock.Now})
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

var tokenLine = regexp.MustCompile(`Setup token: (\S+)`)

// start runs Start and returns the printed token, or "" if none was printed.
func (e *env) start(s *Service) string {
	e.t.Helper()
	e.console.Reset()
	if err := s.Start(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
	m := tokenLine.FindStringSubmatch(e.console.String())
	if m == nil {
		return ""
	}
	return m[1]
}

func (e *env) setting(name string) string {
	e.t.Helper()
	var v string
	if err := e.db.App.QueryRow(e.t.Context(), `SELECT COALESCE((SELECT value #>> '{}' FROM onm.setting WHERE key = $1), '')`, name).Scan(&v); err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e *env) actions() []string {
	e.t.Helper()
	rows, err := e.db.App.Query(e.t.Context(), `SELECT action || ':' || outcome FROM onm.audit_record WHERE action LIKE 'setup.%' ORDER BY seq`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func words(w ...string) string { return strings.Join(w, "-") }

var (
	adminSecret = words("Granite", "Willow", "Compass", "72")
	addr        = netip.MustParseAddr("192.0.2.30")
)

func admin(name string) Admin {
	return Admin{Username: name, DisplayName: "First admin", Password: adminSecret}
}

func TestSetupLifecycle(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.service()

	first := e.start(s)
	if len(first) < 16 {
		t.Fatalf("no setup token printed: %q", e.console)
	}
	if got := e.setting(settings.SetupTokenHash); got != digest(first) || strings.Contains(got, first) {
		t.Fatalf("stored %q, want only the digest", got)
	}
	wantExpiry := e.clock.Now().UTC().Add(TokenLifetime).Truncate(time.Second).Format(time.RFC3339)
	if got := e.setting(settings.SetupTokenExpiresAt); got != wantExpiry {
		t.Fatalf("expiry %q, want %q", got, wantExpiry)
	}
	if !strings.Contains(e.console.String(), "Expires:     "+wantExpiry) {
		t.Fatalf("notice does not show the expiry: %q", e.console)
	}
	if required, err := s.Required(ctx); err != nil || !required {
		t.Fatalf("required = %v, %v", required, err)
	}

	// A restart before completion replaces the token.
	s = e.service()
	second := e.start(s)
	if second == "" || second == first {
		t.Fatalf("restart printed %q after %q", second, first)
	}
	if _, err := s.Complete(ctx, first, admin("admin"), addr); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("old token: %v", err)
	}
	// Refused attempts are throttled.
	var throttled *ThrottledError
	if _, err := s.Complete(ctx, second, admin("admin"), addr); !errors.As(err, &throttled) || throttled.RetryAfter <= 0 {
		t.Fatalf("immediate retry: %v", err)
	}
	e.clock.advance(2 * time.Second)

	// The password policy applies, and a refused password keeps the token.
	weak := admin("admin")
	weak.Password = "admin-admin-admin"
	var policy *password.PolicyError
	if _, err := s.Complete(ctx, second, weak, addr); !errors.As(err, &policy) {
		t.Fatalf("weak password: %v", err)
	}

	user, err := s.Complete(ctx, second, admin("admin"), addr)
	if err != nil {
		t.Fatal(err)
	}
	if len(user.Roles) != 1 || user.Roles[0].Role != "admin" || user.Roles[0].SiteID != nil || user.Status != store.StatusActive {
		t.Fatalf("created %+v", user)
	}
	creds, err := e.store.CredentialsByUsername(ctx, "admin")
	if err != nil || e.hasher.Verify(adminSecret, string(creds.PasswordHash)) != nil {
		t.Fatalf("admin password not stored as a hash: %v", err)
	}
	if e.setting(settings.SetupCompleted) != "true" || e.setting(settings.SetupTokenHash) != "" || e.setting(settings.SetupTokenExpiresAt) != "" {
		t.Fatal("completion did not disable setup")
	}
	if required, err := s.Required(ctx); err != nil || required {
		t.Fatalf("required after completion = %v, %v", required, err)
	}

	// Every later call returns setup-completed, with the same token too.
	e.clock.advance(2 * time.Second)
	if _, err := s.Complete(ctx, second, admin("other"), addr); !errors.Is(err, ErrCompleted) {
		t.Fatalf("second completion: %v", err)
	}
	// A restart after completion never prints a token.
	if token := e.start(e.service()); token != "" || e.console.Len() != 0 {
		t.Fatalf("restart after completion printed %q", e.console)
	}

	want := []string{"setup.failed:denied", "setup.failed:denied", "setup.completed:success", "setup.failed:denied"}
	if got := e.actions(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("audit %v, want %v", got, want)
	}

	// Neither token nor password is stored in clear anywhere (SEC-007, SEC-023).
	secrets := canary.NewSet()
	secrets.Add("first setup token", first)
	secrets.Add("second setup token", second)
	secrets.Add("admin password", adminSecret)
	secrets.AssertClean(t, "database", e.dump(ctx))
}

// TestSetupTokenExpires checks Q-M1-SEC-1: a token is refused from
// TokenLifetime after it was issued, and a restart issues a new one that works.
func TestSetupTokenExpires(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.service()
	first := e.start(s)

	// At its expiry the token is refused with the same error as a wrong token.
	e.clock.advance(TokenLifetime)
	if _, err := s.Complete(ctx, first, admin("admin"), addr); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("expired token: %v", err)
	}
	if required, err := s.Required(ctx); err != nil || !required {
		t.Fatalf("setup no longer required after an expired token: %v, %v", required, err)
	}
	var reason string
	if err := e.db.App.QueryRow(ctx, `SELECT details->>'reason' FROM onm.audit_record WHERE action = 'setup.failed' ORDER BY seq DESC LIMIT 1`).Scan(&reason); err != nil || reason != "expired" {
		t.Fatalf("audit reason %q, %v; want expired", reason, err)
	}

	// A restart issues a new token with a new expiry.
	e.clock.advance(2 * time.Second)
	s = e.service()
	second := e.start(s)
	if second == "" || second == first {
		t.Fatalf("restart printed %q after %q", second, first)
	}
	e.clock.advance(TokenLifetime - time.Minute)
	if _, err := s.Complete(ctx, second, admin("admin"), addr); err != nil {
		t.Fatalf("new token before its expiry: %v", err)
	}
	if e.setting(settings.SetupTokenExpiresAt) != "" {
		t.Fatal("completion left the expiry behind")
	}
}

// TestTokenWithoutExpiryIsRefused covers a token stored before the expiry
// existed: it counts as expired until a restart issues a new one.
func TestTokenWithoutExpiryIsRefused(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.service()
	token := e.start(s)
	if _, err := e.settings.SetSystem(ctx, nil, settings.SetupTokenExpiresAt, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, token, admin("admin"), addr); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("token without expiry: %v", err)
	}
}

// dump returns every row of every table in schema onm as JSON text.
func (e *env) dump(ctx context.Context) []byte {
	e.t.Helper()
	rows, err := e.db.Owner.Query(ctx, `SELECT format('%I.%I', schemaname, tablename) FROM pg_tables WHERE schemaname = 'onm' ORDER BY 1`)
	if err != nil {
		e.t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			e.t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	if len(tables) == 0 {
		e.t.Fatal("no tables to scan")
	}
	var out bytes.Buffer
	for _, table := range tables {
		rows, err := e.db.Owner.Query(ctx, `SELECT row_to_json(t)::text FROM `+table+` t`)
		if err != nil {
			e.t.Fatal(err)
		}
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				e.t.Fatal(err)
			}
			out.WriteString(line + "\n")
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			e.t.Fatal(err)
		}
	}
	return out.Bytes()
}

func TestConcurrentCompletionHasOneWinner(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.service()
	token := e.start(s)
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			_, errs[i] = s.Complete(ctx, token, admin("racer"+string(rune('a'+i))), netip.AddrFrom4([4]byte{192, 0, 2, byte(40 + i)}))
		})
	}
	wg.Wait()
	wins := 0
	for _, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrCompleted):
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	var users int
	if err := e.db.App.QueryRow(ctx, `SELECT count(*) FROM onm.app_user`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if wins != 1 || users != 1 {
		t.Fatalf("%d completions succeeded, %d users exist; want exactly one", wins, users)
	}
}

func TestExistingUserClosesSetup(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	if _, err := e.store.CreateUser(ctx, store.NewUser{Username: "existing", DisplayName: "Existing"}); err != nil {
		t.Fatal(err)
	}
	// A token left from an earlier start is cleared.
	if _, err := e.settings.SetSystem(ctx, nil, settings.SetupTokenHash, digest("left-over-token-value")); err != nil {
		t.Fatal(err)
	}
	s := e.service()
	if token := e.start(s); token != "" || e.console.Len() != 0 {
		t.Fatalf("printed %q although a user exists", e.console)
	}
	if e.setting(settings.SetupCompleted) != "true" || e.setting(settings.SetupTokenHash) != "" {
		t.Fatal("setup was not closed")
	}
	if _, err := s.Complete(ctx, "left-over-token-value", admin("admin"), addr); !errors.Is(err, ErrCompleted) {
		t.Fatalf("completion: %v", err)
	}
}
