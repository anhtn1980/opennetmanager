package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/jackc/pgx/v5/pgxpool"

	auditapi "github.com/anhtn1980/opennetmanager/internal/api/gen/audit"
	auth "github.com/anhtn1980/opennetmanager/internal/api/gen/auth"
	credentials "github.com/anhtn1980/opennetmanager/internal/api/gen/credentials"
	discovery "github.com/anhtn1980/opennetmanager/internal/api/gen/discovery"
	endpoints "github.com/anhtn1980/opennetmanager/internal/api/gen/endpoints"
	export "github.com/anhtn1980/opennetmanager/internal/api/gen/export"
	historyapi "github.com/anhtn1980/opennetmanager/internal/api/gen/history"
	identity "github.com/anhtn1980/opennetmanager/internal/api/gen/identity"
	inventory "github.com/anhtn1980/opennetmanager/internal/api/gen/inventory"
	jobs "github.com/anhtn1980/opennetmanager/internal/api/gen/jobs"
	settingsapi "github.com/anhtn1980/opennetmanager/internal/api/gen/settings"
	setup "github.com/anhtn1980/opennetmanager/internal/api/gen/setup"
	sightings "github.com/anhtn1980/opennetmanager/internal/api/gen/sightings"
	sites "github.com/anhtn1980/opennetmanager/internal/api/gen/sites"
	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	stream "github.com/anhtn1980/opennetmanager/internal/api/gen/stream"
	system "github.com/anhtn1980/opennetmanager/internal/api/gen/system"
	tokens "github.com/anhtn1980/opennetmanager/internal/api/gen/tokens"
	topology "github.com/anhtn1980/opennetmanager/internal/api/gen/topology"
	users "github.com/anhtn1980/opennetmanager/internal/api/gen/users"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/history"
	"github.com/anhtn1980/opennetmanager/internal/httpserver"
	"github.com/anhtn1980/opennetmanager/internal/platform/db"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
	"github.com/anhtn1980/opennetmanager/web"
)

// Operation describes the contract route selected before the security chain.
type Operation struct {
	Pattern, ID, Permission string
	StepUp                  bool
}

type operationKey struct{}
type bearerKey struct{}

// WithBearerAuthentication marks the credentials actually used. Authn must
// only call this after authenticating a bearer token, with no cookie fallback.
func WithBearerAuthentication(ctx context.Context) context.Context {
	return context.WithValue(ctx, bearerKey{}, true)
}

func cookieAuthenticated(r *http.Request) bool {
	bearer, _ := r.Context().Value(bearerKey{}).(bool)
	return !bearer && httpx.HasSessionCookie(r)
}

func RequestOperation(r *http.Request) (Operation, bool) {
	op, ok := r.Context().Value(operationKey{}).(Operation)
	return op, ok
}

type Options struct {
	Registry *Registry
	Now      func() time.Time
}

func (o Options) registry() *Registry {
	if o.Registry != nil {
		return o.Registry
	}
	return &defaults
}

// Application holds the initialized transport and dependencies. Close it after
// Run returns, or after serving requests directly through Handler in tests.
type Application struct {
	deps       Deps
	registry   *Registry
	public     *httpserver.Server
	maint      *pgxpool.Pool
	partitions *partman.Manager
	masterKey  config.MasterKey
}

func New(ctx context.Context, deps Deps, opts Options) (*Application, error) {
	registry := opts.registry()
	if err := registry.checkSecurity(); err != nil {
		return nil, err
	}
	if deps.Config == nil || deps.Logger == nil {
		return nil, errors.New("app: configuration and logger are required")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	cfg := *deps.Config
	appPool, maint, err := openPools(ctx, &cfg)
	if err != nil {
		return nil, err
	}
	masterKey := cfg.MasterKey
	cfg.Database = config.Database{}
	cfg.MasterKey = config.MasterKey{}
	deps.Config, deps.App = &cfg, appPool
	a := &Application{deps: deps, registry: registry, maint: maint, masterKey: masterKey}
	if err := a.initialize(ctx, opts.Now); err != nil {
		a.Close()
		return nil, err
	}
	return a, nil
}

func (a *Application) Handler() http.Handler { return a.public.Handler() }

func (a *Application) Close() {
	a.maint.Close()
	a.deps.App.Close()
}

func openPools(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, *pgxpool.Pool, error) {
	if !cfg.Database.App.Value.IsSet() || !cfg.Database.Maint.Value.IsSet() {
		return nil, nil, errors.New("app: app and maintenance database DSNs are required")
	}
	if err := migrateDatabase(ctx, cfg); err != nil {
		return nil, nil, err
	}
	app, err := db.NewAppPool(ctx, cfg.Database.App.Value.Reveal())
	if err != nil {
		return nil, nil, err
	}
	maint, err := db.NewMaintPool(ctx, cfg.Database.Maint.Value.Reveal())
	if err != nil {
		app.Close()
		return nil, nil, err
	}
	return app, maint, nil
}

func migrateDatabase(ctx context.Context, cfg *config.Config) error {
	dsn, env, err := db.OwnerDSN(cfg)
	if err != nil {
		return err
	}
	owner, err := db.NewOwnerPool(ctx, dsn)
	if err != nil {
		return err
	}
	defer owner.Close()
	_, err = db.Migrate(ctx, owner, env, nil)
	return err
}

func (a *Application) initialize(ctx context.Context, now func() time.Time) error {
	d := a.deps
	var err error
	d.Metrics, err = metrics.New()
	if err != nil {
		return err
	}
	partitions, err := partman.New(a.maint, d.Metrics)
	if err != nil {
		return err
	}
	a.partitions = partitions
	if err := audit.RegisterPartitions(partitions); err != nil {
		return err
	}
	if err := history.RegisterPartitions(partitions); err != nil {
		return err
	}
	if _, err := partitions.EnsurePartitions(ctx, now()); err != nil {
		return err
	}

	d.Audit = audit.NewWriter(d.App)
	d.Settings, err = settings.New(ctx, d.App, settingsAudit{d.Audit}, settings.WithDeploymentDefaults(
		int(d.Config.Session.IdleTimeout/time.Minute), int(d.Config.Session.AbsoluteTimeout/time.Hour), d.Config.Telemetry.UpdateCheck,
	))
	if err != nil {
		return err
	}
	expected, err := migrate.Load(migrations.FS)
	if err != nil {
		return err
	}
	check := func(ctx context.Context) error {
		return checkReady(ctx, StartupDeps{Deps: d, MasterKey: a.masterKey}, a.registry, partitions, expected, now())
	}
	if err := check(ctx); err != nil {
		return err
	}

	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		return err
	}
	// The server that loads the certificate is built after the routes, so
	// the system information reads its fingerprint when asked.
	d.TLSFingerprint = func() string {
		if a.public == nil {
			return ""
		}
		return a.public.CertificateFingerprint()
	}
	api, err := buildAPI(d, a.registry, problems, check)
	if err != nil {
		return err
	}
	ui, err := fs.Sub(web.FS, "dist")
	if err != nil {
		return err
	}
	transport := httpserver.OptionsFromConfig(d.Config)
	transport.Logger, transport.API, transport.UI = d.Logger, api.handler, ui
	transport.Route, transport.BodyLimit = api.template, api.bodyLimit
	transport.Problem = httpserver.ProblemWriterFunc(func(w http.ResponseWriter, r *http.Request, _ int, code string) {
		problems.Write(w, r, &httpx.Problem{Code: httpx.Code(code)})
	})
	a.public, err = httpserver.New(transport)
	a.deps = d
	return err
}

func (a *Application) Run(ctx context.Context) (result error) {
	d := BackgroundDeps{Deps: a.deps, Partitions: a.partitions, Maint: a.maint}
	registry := a.registry
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for _, name := range slices.Sorted(maps.Keys(registry.backgrounds)) {
		hook := registry.backgrounds[name]
		if err := hook.start(ctx, d); err != nil {
			return fmt.Errorf("start %s: %w", name, err)
		}
		defer func() {
			cancel()
			stop, done := context.WithTimeout(context.WithoutCancel(ctx), d.Config.HTTP.ShutdownTimeout)
			defer done()
			result = errors.Join(result, hook.stop(stop, d))
		}()
	}
	return serve(ctx, a.public, d.Metrics.NewManagementServer(d.Config.Listen.Management), d.Config.HTTP.ShutdownTimeout)
}

func serve(ctx context.Context, public *httpserver.Server, management *http.Server, timeout time.Duration) error {
	listener, err := net.Listen("tcp", management.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := public.Listen(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 2)
	go func() { done <- public.Run(ctx) }()
	go func() {
		err := management.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		done <- err
	}()
	var result error
	received := 0
	select {
	case <-ctx.Done():
	case result = <-done:
		received++
	}
	cancel()
	shutdown, stop := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer stop()
	if err := management.Shutdown(shutdown); err != nil {
		result = errors.Join(result, err, management.Close())
	}
	for ; received < 2; received++ {
		result = errors.Join(result, <-done)
	}
	return result
}

func checkReady(ctx context.Context, d StartupDeps, registry *Registry, partitions *partman.Manager, expected []migrate.Migration, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := d.App.Ping(ctx); err != nil {
		return fmt.Errorf("application database: %w", err)
	}
	for _, migration := range expected {
		var checksum []byte
		err := d.App.QueryRow(ctx, "SELECT checksum FROM onm.schema_migration WHERE version = $1", migration.Version).Scan(&checksum)
		if err != nil {
			return fmt.Errorf("migration %d: %w", migration.Version, err)
		}
		if !bytes.Equal(checksum, migration.Checksum) {
			return fmt.Errorf("migration %d checksum mismatch", migration.Version)
		}
	}
	missing, err := partitions.Check(ctx, now)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("%d required partitions missing", len(missing))
	}
	for _, name := range slices.Sorted(maps.Keys(registry.checks)) {
		if err := registry.checks[name](ctx, d); err != nil {
			return fmt.Errorf("startup check %s: %w", name, err)
		}
	}
	return nil
}

type apiRoutes struct {
	handler http.Handler
	match   *http.ServeMux
	ops     map[string]Operation
}

func (a apiRoutes) route(r *http.Request) string {
	_, pattern := a.match.Handler(r)
	return pattern
}

func (a apiRoutes) template(r *http.Request) string {
	_, path, _ := strings.Cut(a.route(r), " ")
	return path
}

func (a apiRoutes) bodyLimit(r *http.Request) int64 {
	switch a.ops[a.route(r)].ID {
	case "login", "completeSetup":
		return 64 << 10
	default:
		return 0
	}
}

type systemStatus struct {
	system.Unimplemented
	ready    func(context.Context) error
	problems *httpx.Problems
}

func (s systemStatus) GetHealth(w http.ResponseWriter, _ *http.Request) {
	writeStatus(w, system.Health{Status: system.Ok})
}

func (s systemStatus) GetReadiness(w http.ResponseWriter, r *http.Request) {
	if err := s.ready(r.Context()); err != nil {
		s.problems.Write(w, r, &httpx.Problem{Code: httpx.CodeServiceUnavailable})
		return
	}
	writeStatus(w, system.Readiness{Status: system.Ready})
}

func writeStatus(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

// stubMux tracks exact generated route patterns so coverage can be checked
// at startup without making requests or invoking a handler.
type stubMux struct {
	*http.ServeMux
	routes map[string]struct{}
}

func (m *stubMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.ServeMux.HandleFunc(pattern, handler)
	m.routes[pattern] = struct{}{}
}

type groupMux struct {
	mux     *http.ServeMux
	allowed map[string]bool
}

func (m groupMux) Handle(pattern string, handler http.Handler) {
	if !m.allowed[pattern] {
		panic(fmt.Sprintf("route %q is outside the registered OpenAPI group or reserved", pattern))
	}
	m.mux.Handle(pattern, handler)
}

func (m groupMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(handler))
}

func (m groupMux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mux.ServeHTTP(w, r)
}

func buildAPI(d Deps, registry *Registry, problems *httpx.Problems, ready func(context.Context) error) (routes apiRoutes, err error) {
	if err := registry.checkSecurity(); err != nil {
		return routes, err
	}
	// ServeMux reports invalid or conflicting route registrations by panic.
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("app: mount API routes: %v", recovered)
		}
	}()
	validator, err := httpx.NewValidator(problems, httpx.ValidatorOptions{DeferIfMatch: true})
	if err != nil {
		return routes, err
	}
	doc, err := spec.Load()
	if err != nil {
		return routes, err
	}
	stubs := &stubMux{ServeMux: http.NewServeMux(), routes: make(map[string]struct{})}
	auditapi.HandlerFromMux(auditapi.Unimplemented{}, stubs)
	auth.HandlerFromMux(auth.Unimplemented{}, stubs)
	credentials.HandlerFromMux(credentials.Unimplemented{}, stubs)
	discovery.HandlerFromMux(discovery.Unimplemented{}, stubs)
	endpoints.HandlerFromMux(endpoints.Unimplemented{}, stubs)
	export.HandlerFromMux(export.Unimplemented{}, stubs)
	historyapi.HandlerFromMux(historyapi.Unimplemented{}, stubs)
	identity.HandlerFromMux(identity.Unimplemented{}, stubs)
	inventory.HandlerFromMux(inventory.Unimplemented{}, stubs)
	jobs.HandlerFromMux(jobs.Unimplemented{}, stubs)
	settingsapi.HandlerFromMux(settingsapi.Unimplemented{}, stubs)
	setup.HandlerFromMux(setup.Unimplemented{}, stubs)
	sightings.HandlerFromMux(sightings.Unimplemented{}, stubs)
	sites.HandlerFromMux(sites.Unimplemented{}, stubs)
	stream.HandlerFromMux(stream.Unimplemented{}, stubs)
	system.HandlerFromMux(systemStatus{ready: ready, problems: problems}, stubs)
	tokens.HandlerFromMux(tokens.Unimplemented{}, stubs)
	topology.HandlerFromMux(topology.Unimplemented{}, stubs)
	users.HandlerFromMux(users.Unimplemented{}, stubs)
	routes.match, routes.ops = http.NewServeMux(), map[string]Operation{}
	groups := make(map[string]map[string]bool)
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			permission, ok := op.Extensions["x-onm-permission"].(string)
			if !ok || permission == "" {
				return routes, fmt.Errorf("operation %s has no permission", op.OperationID)
			}
			stepUp, _ := op.Extensions["x-onm-step-up"].(bool)
			pattern := method + " " + path
			if _, ok := stubs.routes[pattern]; !ok {
				return routes, fmt.Errorf("operation %s has no generated route", op.OperationID)
			}
			for _, group := range op.Tags {
				if groups[group] == nil {
					groups[group] = make(map[string]bool)
				}
				groups[group][pattern] = op.OperationID != "getHealth" && op.OperationID != "getReadiness"
			}
			routes.ops[pattern] = Operation{Pattern: pattern, ID: op.OperationID, Permission: permission, StepUp: stepUp}
			routes.match.Handle(pattern, http.NotFoundHandler())
		}
	}
	for pattern := range stubs.routes {
		if _, exists := routes.ops[pattern]; !exists {
			return routes, fmt.Errorf("generated route %q is absent from the OpenAPI contract", pattern)
		}
	}
	mounted := http.NewServeMux()
	for _, group := range slices.Sorted(maps.Keys(registry.mounts)) {
		allowed := groups[group]
		if allowed == nil {
			return routes, fmt.Errorf("unknown API group %q", group)
		}
		registry.mounts[group](groupMux{mux: mounted, allowed: allowed}, d)
	}
	dispatch := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		op, _ := RequestOperation(r)
		if _, pattern := mounted.Handler(r); pattern == op.Pattern {
			mounted.ServeHTTP(w, r)
			return
		}
		stubs.ServeHTTP(w, r)
	})
	chain, err := registry.chain(d, dispatch,
		middleware{CSRF, "csrf", fixedMiddleware(problems.CSRF(httpx.CSRFOptions{CookieAuthenticated: cookieAuthenticated}))},
		middleware{Validate, "openapi", fixedMiddleware(validator.Middleware)},
		middleware{ETag, "if-match", fixedMiddleware(validator.RequireIfMatch)},
	)
	if err != nil {
		return routes, err
	}
	routes.handler = d.Metrics.HTTP().Middleware(routes.template)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		op, ok := routes.ops[routes.route(r)]
		if !ok {
			problems.Write(w, r, &httpx.Problem{Code: httpx.CodeNotFound})
			return
		}
		chain.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), operationKey{}, op)))
	}))
	return routes, nil
}
