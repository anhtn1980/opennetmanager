// Package db opens the PostgreSQL connection pools of OpenNetManager and
// applies the embedded migrations.
//
// There is one constructor per database role (SPEC-001 §4.18, SEC-075):
//
//   - NewAppPool (onm_app) serves all normal work, including every request.
//     It refuses a role that could run DDL.
//   - NewOwnerPool (onm_owner) is for the migration code path only.
//   - NewMaintPool (onm_maint) is for partition and retention code only.
//
// Each takes its own DSN. Code that handles requests is given the app pool and
// nothing else.
package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Database roles created by migration 0001.
const (
	RoleOwner    = "onm_owner"
	RoleApp      = "onm_app"
	RoleMaint    = "onm_maint"
	RoleReadonly = "onm_readonly"
)

// ErrPrivilegedRole is returned by NewAppPool for a DSN whose role has more
// rights than the server may use for normal work, or could regain them.
var ErrPrivilegedRole = errors.New("database role is too privileged for the application pool")

// roleParams are connection parameters that can change the role of a session
// after login, so that the login role is not the one that gets checked and can
// be returned to with SET ROLE NONE. "options" can carry either of the others.
var roleParams = []string{"role", "session_authorization", "options"}

// Option adjusts a pool configuration.
type Option func(*pgxpool.Config)

// WithMaxConns limits the size of a pool.
func WithMaxConns(n int32) Option {
	return func(c *pgxpool.Config) { c.MaxConns = n }
}

// NewOwnerPool connects with the DSN of the role that owns the schema and runs
// migrations. Do not use it to serve requests.
func NewOwnerPool(ctx context.Context, dsn string, opts ...Option) (*pgxpool.Pool, error) {
	return open(ctx, "owner", dsn, append([]Option{WithMaxConns(2)}, opts...))
}

// NewMaintPool connects with the DSN of the maintenance role (partition
// management and retention). Do not use it to serve requests.
func NewMaintPool(ctx context.Context, dsn string, opts ...Option) (*pgxpool.Pool, error) {
	return open(ctx, "maint", dsn, append([]Option{WithMaxConns(2)}, opts...))
}

// privileges lists why the current role must not serve requests.
const privileges = `
SELECT current_user, array_remove(ARRAY[
  CASE WHEN session_user <> current_user
       THEN 'was switched to after logging in as ' || quote_ident(session_user) END,
  CASE WHEN r.rolsuper THEN 'is a superuser' END,
  CASE WHEN r.rolcreaterole THEN 'may create roles' END,
  CASE WHEN r.rolcreatedb THEN 'may create databases' END,
  CASE WHEN EXISTS (SELECT 1 FROM pg_catalog.pg_roles p
                    WHERE p.rolname IN ('onm_owner', 'onm_maint')
                      AND pg_has_role(r.oid, p.oid, 'MEMBER'))
       THEN 'is onm_owner or onm_maint, or a member of one' END,
  (SELECT 'is a member of ' || string_agg(p.rolname::text, ', ' ORDER BY p.rolname)
   FROM pg_catalog.pg_roles p
   WHERE p.rolname IN ('pg_execute_server_program', 'pg_read_server_files', 'pg_write_server_files',
                       'pg_read_all_data', 'pg_write_all_data')
     AND pg_has_role(r.oid, p.oid, 'MEMBER')),
  CASE WHEN EXISTS (SELECT 1 FROM pg_catalog.pg_class c
                    JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
                    WHERE n.nspname = 'onm' AND pg_has_role(r.oid, c.relowner, 'MEMBER'))
       THEN 'owns objects in schema onm, or is a member of their owner' END,
  CASE WHEN has_database_privilege(r.oid, current_database(), 'CREATE')
       THEN 'may create schemas' END,
  (SELECT 'may create objects in schema ' || string_agg(n.nspname, ', ' ORDER BY n.nspname)
   FROM pg_catalog.pg_namespace n
   WHERE n.nspname !~ '^pg_' AND has_schema_privilege(r.oid, n.oid, 'CREATE'))
], NULL)
FROM pg_catalog.pg_roles r WHERE r.rolname = current_user`

// NewAppPool connects with the DSN of the application role. It fails with
// ErrPrivilegedRole if the DSN (or PGOPTIONS) sets role, session_authorization
// or options; if the session's role differs from the login role; or if that
// role is a superuser, may create roles or databases, is or belongs to
// onm_owner or onm_maint or a predefined role that reaches all data or the
// server's files and programs, owns anything in schema onm, or may create
// schemas in the database or objects in any of its schemas.
func NewAppPool(ctx context.Context, dsn string, opts ...Option) (*pgxpool.Pool, error) {
	pool, err := open(ctx, "app", dsn, opts, rejectRoleParams)
	if err != nil {
		return nil, err
	}
	var role string
	var reasons []string
	err = pool.QueryRow(ctx, privileges).Scan(&role, &reasons)
	if err == nil && len(reasons) > 0 {
		err = fmt.Errorf("%w: %q %s", ErrPrivilegedRole, role, strings.Join(reasons, ", "))
	}
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("app pool: %w", err)
	}
	return pool, nil
}

func rejectRoleParams(c *pgxpool.Config) error {
	for name := range c.ConnConfig.RuntimeParams {
		// Parameter names are not case sensitive in PostgreSQL.
		if p := strings.ToLower(name); slices.Contains(roleParams, p) {
			return fmt.Errorf("%w: the connection sets %q", ErrPrivilegedRole, p)
		}
	}
	return nil
}

func open(ctx context.Context, kind, dsn string, opts []Option, checks ...func(*pgxpool.Config) error) (*pgxpool.Pool, error) {
	// An empty DSN would silently fall back to the PG* variables.
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("%s pool: no DSN configured", kind)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// The parse error may quote parts of the DSN; it is not passed on.
		return nil, fmt.Errorf("%s pool: invalid DSN", kind)
	}
	for _, check := range checks {
		if err := check(cfg); err != nil {
			return nil, fmt.Errorf("%s pool: %w", kind, err)
		}
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = "onm-" + kind
	cfg.ConnConfig.RuntimeParams["search_path"] = "onm, public"
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	for _, o := range opts {
		o(cfg)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("%s pool: %w", kind, err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("%s pool: connect: %w", kind, err)
	}
	return pool, nil
}
