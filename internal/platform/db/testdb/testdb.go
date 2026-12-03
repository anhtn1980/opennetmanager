// Package testdb is the shared PostgreSQL 16 harness of the integration tests.
//
//	func TestThing(t *testing.T) {
//		d := testdb.New(t) // a private, migrated database
//		_, err := d.App.Exec(ctx, "INSERT INTO setting (key, value) VALUES ('a', '1')")
//	}
//
// The server is the one named by ONM_TEST_DATABASE_URL (a postgres:// URL of a
// superuser) or, without that variable, a throwaway container started once per
// test process with testcontainers-go, which needs Docker. A test fails when
// neither is available; it is never skipped silently.
//
// Isolation: the migrations are applied once to a template database, and every
// New clones it. Provisioning is serialised by an advisory lock, so packages
// tested in parallel can share one server.
//
// The harness sets login and passwords on the cluster-wide onm_* roles. Point
// ONM_TEST_DATABASE_URL at a disposable server only. It refuses a cluster whose
// roles can already log in and were not set up by it, and one that has such
// roles next to databases other than postgres and its own. Use one spelling of
// the URL per server: the role passwords are derived from it.
package testdb

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/anhtn1980/opennetmanager/internal/platform/db"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
)

const (
	// Image is the PostgreSQL image, pinned by digest (postgres:16-bookworm).
	Image = "docker.io/library/postgres:16-bookworm@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37"
	// EnvURL names an existing server to use instead of a container.
	EnvURL = "ONM_TEST_DATABASE_URL"
)

const (
	// roleMark labels roles whose login the harness manages.
	roleMark = "login managed by internal/platform/db/testdb"
	// lockKey serialises provisioning on a shared server ("onmtest").
	lockKey  int64 = 0x6f6e6d74657374
	timeout        = 5 * time.Minute
	maxConns       = 4
)

var roles = []string{db.RoleOwner, db.RoleApp, db.RoleMaint, db.RoleReadonly}

// DB is one private database with a pool per role.
type DB struct {
	Name string
	// Admin connects as the superuser of the test server.
	Admin *pgxpool.Pool
	Owner *pgxpool.Pool
	App   *pgxpool.Pool
	Maint *pgxpool.Pool

	AdminDSN, OwnerDSN, AppDSN, MaintDSN string
}

// New returns a private database with all migrations applied. It is dropped
// when the test ends.
func New(t testing.TB) *DB {
	t.Helper()
	return forTest(t, false)
}

// NewEmpty returns a private database without any migration, for tests of the
// migration runner. The roles exist and onm_owner may create schemas in it.
func NewEmpty(t testing.TB) *DB {
	t.Helper()
	return forTest(t, true)
}

func forTest(t testing.TB, empty bool) *DB {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	d, closeDB, err := open(ctx, empty)
	if err != nil {
		t.Fatalf("testdb: %v", err)
	}
	t.Cleanup(func() {
		if err := closeDB(); err != nil {
			t.Errorf("testdb: %v", err)
		}
	})
	return d
}

// Open is New for programs such as tools/schemasnap. The returned function
// closes the pools and drops the database.
func Open(ctx context.Context) (*DB, func() error, error) {
	return open(ctx, false)
}

var server struct {
	once      sync.Once
	err       error
	admin     *url.URL
	password  string
	template  string
	terminate func()
}

func open(ctx context.Context, empty bool) (*DB, func() error, error) {
	server.once.Do(func() { server.err = provision(ctx) })
	if server.err != nil {
		return nil, nil, server.err
	}

	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return nil, nil, err
	}
	name := "onm_t_" + hex.EncodeToString(suffix)
	template := server.template
	if empty {
		template = "template1"
	}
	err := withLock(ctx, func(c *pgx.Conn) error {
		if _, err := c.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+template); err != nil {
			return err
		}
		// Database privileges are not copied from the template: repeat what
		// 0001 does. An empty database is left for 0001 to restrict.
		stmt := "GRANT CREATE, TEMPORARY ON DATABASE " + name + " TO " + db.RoleOwner
		if !empty {
			stmt += "; REVOKE TEMPORARY ON DATABASE " + name + " FROM PUBLIC"
		}
		_, err := c.Exec(ctx, stmt)
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create database: %w", err)
	}

	d := &DB{
		Name:     name,
		AdminDSN: dsn(name, nil),
		OwnerDSN: dsn(name, url.UserPassword(db.RoleOwner, server.password)),
		AppDSN:   dsn(name, url.UserPassword(db.RoleApp, server.password)),
		MaintDSN: dsn(name, url.UserPassword(db.RoleMaint, server.password)),
	}
	closeDB := func() error {
		for _, p := range []*pgxpool.Pool{d.Admin, d.Owner, d.App, d.Maint} {
			if p != nil {
				p.Close()
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return withLock(ctx, func(c *pgx.Conn) error {
			_, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
			return err
		})
	}
	if d.Admin, err = adminPool(ctx, d.AdminDSN); err == nil {
		d.Owner, err = db.NewOwnerPool(ctx, d.OwnerDSN, db.WithMaxConns(maxConns))
	}
	if err == nil {
		d.App, err = db.NewAppPool(ctx, d.AppDSN, db.WithMaxConns(maxConns))
	}
	if err == nil {
		d.Maint, err = db.NewMaintPool(ctx, d.MaintDSN, db.WithMaxConns(maxConns))
	}
	if err != nil {
		return nil, nil, errors.Join(err, closeDB())
	}
	return d, closeDB, nil
}

func adminPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid admin DSN")
	}
	cfg.MaxConns = maxConns
	return pgxpool.NewWithConfig(ctx, cfg)
}

func dsn(database string, user *url.Userinfo) string {
	u := *server.admin
	u.Path = "/" + database
	if user != nil {
		u.User = user
	}
	return u.String()
}

// provision finds or starts the server, builds the migrated template database
// and gives the roles a login.
func provision(ctx context.Context) error {
	raw := os.Getenv(EnvURL)
	if raw == "" {
		var err error
		if raw, err = startContainer(ctx); err != nil {
			return fmt.Errorf("start PostgreSQL container (set %s to use an existing server): %w", EnvURL, err)
		}
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return fmt.Errorf("%s must be a postgres:// URL", EnvURL)
	}
	server.admin = u
	// The same for every process using this server, and nowhere in the code.
	sum := sha256.Sum256([]byte("onm-testdb:" + raw))
	server.password = hex.EncodeToString(sum[:16])

	files, err := migrate.Load(migrations.FS)
	if err != nil {
		return err
	}
	h := sha256.New()
	for _, m := range files {
		fmt.Fprintf(h, "%d:%x\n", m.Version, m.Checksum)
	}
	server.template = "onm_tmpl_" + hex.EncodeToString(h.Sum(nil))[:16]

	// On failure every later test of the process reports the same error.
	return withLock(ctx, func(c *pgx.Conn) error {
		if err := checkCluster(ctx, c); err != nil {
			return err
		}
		if err := buildTemplate(ctx, c); err != nil {
			return fmt.Errorf("build template database: %w", err)
		}
		for _, r := range roles {
			// The password is hexadecimal, so it needs no quoting.
			stmt := fmt.Sprintf("ALTER ROLE %s WITH LOGIN PASSWORD '%s'; COMMENT ON ROLE %s IS '%s'", r, server.password, r, roleMark)
			if _, err := c.Exec(ctx, stmt); err != nil {
				return fmt.Errorf("set login of %s: %w", r, err)
			}
		}
		return nil
	})
}

func checkCluster(ctx context.Context, c *pgx.Conn) error {
	var version int
	if err := c.QueryRow(ctx, "SELECT current_setting('server_version_num')::int").Scan(&version); err != nil {
		return err
	}
	if version < 160000 {
		return fmt.Errorf("PostgreSQL 16 or newer is required, the server reports %d", version)
	}
	var foreign []string
	err := c.QueryRow(ctx, `SELECT coalesce(array_agg(rolname::text), '{}') FROM pg_catalog.pg_roles
		WHERE rolname::text = ANY($1::text[]) AND rolcanlogin
		  AND shobj_description(oid, 'pg_authid') IS DISTINCT FROM $2`, roles, roleMark).Scan(&foreign)
	if err != nil {
		return err
	}
	if len(foreign) > 0 {
		return fmt.Errorf("roles %s can already log in and were not set up by testdb; use a disposable server", strings.Join(foreign, ", "))
	}
	// A migrated database that deployment has not yet given logins looks the
	// same as the harness's own leftovers, except for the databases around it.
	var inUse bool
	err = c.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_roles
			WHERE rolname::text = ANY($1::text[]) AND shobj_description(oid, 'pg_authid') IS DISTINCT FROM $2)
		AND EXISTS (SELECT 1 FROM pg_catalog.pg_database
			WHERE NOT datistemplate AND datname <> 'postgres' AND datname !~ '^onm_(t|tmpl)_')`, roles, roleMark).Scan(&inUse)
	if err != nil {
		return err
	}
	if inUse {
		return errors.New("the server has onm_* roles that testdb did not set up and databases that are not its own; use a disposable server")
	}
	return nil
}

func buildTemplate(ctx context.Context, c *pgx.Conn) error {
	var exists bool
	if err := c.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", server.template).Scan(&exists); err != nil || exists {
		return err
	}
	// Migrate under another name so that an interrupted run is not mistaken
	// for a complete template.
	building := server.template + "_new"
	for _, stmt := range []string{
		"DROP DATABASE IF EXISTS " + building + " WITH (FORCE)",
		"CREATE DATABASE " + building,
	} {
		if _, err := c.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	pool, err := adminPool(ctx, dsn(building, nil))
	if err != nil {
		return err
	}
	_, err = db.Migrate(ctx, pool, "test", nil)
	pool.Close()
	if err != nil {
		return err
	}
	_, err = c.Exec(ctx, "ALTER DATABASE "+building+" RENAME TO "+server.template)
	return err
}

// withLock runs fn on an administrative connection holding the provisioning
// lock.
func withLock(ctx context.Context, fn func(*pgx.Conn) error) error {
	c, err := pgx.Connect(ctx, server.admin.String())
	if err != nil {
		return fmt.Errorf("connect to test server: %w", err)
	}
	// Closing the connection releases the lock.
	defer func() { _ = c.Close(context.WithoutCancel(ctx)) }()
	for {
		var ok bool
		if err := c.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", lockKey).Scan(&ok); err != nil {
			return err
		}
		if ok {
			return fn(c)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// startContainer starts PostgreSQL and returns its admin URL. The container is
// removed by the testcontainers reaper when the process ends.
func startContainer(ctx context.Context) (adminURL string, err error) {
	defer func() {
		// testcontainers-go panics on some hosts without a container runtime.
		if r := recover(); r != nil {
			err = fmt.Errorf("no container runtime: %v", r)
		}
	}()
	const user, database = "postgres", "postgres"
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	password := hex.EncodeToString(random)
	c, err := testcontainers.Run(ctx, Image,
		testcontainers.WithEnv(map[string]string{"POSTGRES_PASSWORD": password}),
		testcontainers.WithExposedPorts("5432/tcp"),
		// Throwaway data: durability is not needed.
		testcontainers.WithCmd("postgres", "-c", "fsync=off", "-c", "max_connections=300"),
		testcontainers.WithWaitStrategy(
			// The first message comes from the initialisation run.
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute),
			wait.ForListeningPort("5432/tcp"),
		),
	)
	if err != nil {
		return "", err
	}
	endpoint, err := c.PortEndpoint(ctx, "5432/tcp", "")
	if err != nil {
		return "", errors.Join(err, testcontainers.TerminateContainer(c))
	}
	u := url.URL{Scheme: "postgres", User: url.UserPassword(user, password), Host: endpoint, Path: "/" + database, RawQuery: "sslmode=disable"}
	return u.String(), nil
}
