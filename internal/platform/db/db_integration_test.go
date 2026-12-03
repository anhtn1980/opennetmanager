//go:build integration

package db_test

import (
	"context"
	"encoding/binary"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/db"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

const insufficientPrivilege = "42501"

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func allowed(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(testContext(t), sql); err != nil {
		t.Errorf("%s: %v", sql, err)
	}
}

func denied(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	_, err := pool.Exec(testContext(t), sql)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege {
		t.Errorf("%s: error = %v, want insufficient privilege", sql, err)
	}
}

// SEC-075: the runtime role has DML only.
func TestRoleGrants(t *testing.T) {
	ctx, d := testContext(t), testdb.New(t)

	allowed(t, d.App, "INSERT INTO setting (key, value) VALUES ('k', '1')")
	allowed(t, d.App, "UPDATE setting SET value = '2' WHERE key = 'k'")
	allowed(t, d.App, "SELECT * FROM setting")
	allowed(t, d.App, "DELETE FROM setting WHERE key = 'k'")
	allowed(t, d.App, "SELECT * FROM schema_migration")

	denied(t, d.App, "CREATE TABLE onm.x (id int)")
	denied(t, d.App, "CREATE TABLE public.x (id int)")
	denied(t, d.App, "CREATE SCHEMA x")
	denied(t, d.App, "ALTER TABLE setting ADD COLUMN x int")
	denied(t, d.App, "DROP TABLE setting")
	denied(t, d.App, "TRUNCATE setting")
	denied(t, d.App, "DELETE FROM schema_migration")
	denied(t, d.App, "UPDATE schema_migration SET version = 99")
	denied(t, d.App, "SET ROLE onm_owner")

	// A table created by a later migration gets the default privileges.
	allowed(t, d.Owner, "CREATE TABLE zz_later (id int)")
	allowed(t, d.App, "INSERT INTO zz_later VALUES (1)")
	allowed(t, d.Maint, "SELECT * FROM zz_later")
	denied(t, d.Maint, "INSERT INTO zz_later VALUES (1)")
	// Retention is granted table by table.
	denied(t, d.Maint, "DELETE FROM zz_later")
	allowed(t, d.Owner, "GRANT DELETE ON zz_later TO onm_maint")
	allowed(t, d.Maint, "DELETE FROM zz_later")
	denied(t, d.App, "DROP TABLE zz_later")
	denied(t, d.App, "CREATE TEMPORARY TABLE zz_temp (id int)")

	// Functions are not executable by PUBLIC.
	allowed(t, d.Owner, "CREATE FUNCTION zz_one() RETURNS int LANGUAGE sql AS 'SELECT 1'")
	var app, maint, readonly bool
	if err := d.Admin.QueryRow(ctx, `SELECT has_function_privilege('onm_app', 'onm.zz_one()', 'EXECUTE'),
		has_function_privilege('onm_maint', 'onm.zz_one()', 'EXECUTE'),
		has_function_privilege('onm_readonly', 'onm.zz_one()', 'EXECUTE')`).Scan(&app, &maint, &readonly); err != nil {
		t.Fatal(err)
	}
	if !app || !maint || readonly {
		t.Errorf("EXECUTE: app %t, maint %t, readonly %t; want true, true, false", app, maint, readonly)
	}

	var rows int
	if err := d.Admin.QueryRow(ctx, `SELECT count(*) FROM pg_roles
		WHERE rolname LIKE 'onm\_%' AND (rolsuper OR rolcreaterole OR rolcreatedb)`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d onm roles have cluster rights (%v)", rows, err)
	}
}

// The partition manager (CARD-M1-12) manages partitions of the parents that
// were handed to onm_maint, and nothing else.
func TestMaintPartitions(t *testing.T) {
	testContext(t)
	d := testdb.New(t)
	allowed(t, d.Owner, "CREATE TABLE zz_events (at timestamptz NOT NULL) PARTITION BY RANGE (at)")
	allowed(t, d.Owner, "ALTER TABLE zz_events OWNER TO onm_maint")
	allowed(t, d.Maint, "CREATE TABLE zz_events_p202601 PARTITION OF zz_events FOR VALUES FROM ('2026-01-01') TO ('2026-02-01')")
	allowed(t, d.App, "INSERT INTO zz_events VALUES ('2026-01-15')")
	allowed(t, d.Owner, "ALTER TABLE zz_events ADD COLUMN note text")
	var read, write bool
	if err := d.Admin.QueryRow(testContext(t), `SELECT has_table_privilege('onm_readonly', 'onm.zz_events_p202601', 'SELECT'),
		has_table_privilege('onm_app', 'onm.zz_events_p202601', 'DELETE')`).Scan(&read, &write); err != nil {
		t.Fatal(err)
	}
	if !read || write {
		t.Errorf("partition made by onm_maint: readonly may read %t, app may delete directly %t", read, write)
	}
	allowed(t, d.Maint, "DROP TABLE zz_events_p202601")
	denied(t, d.App, "CREATE TABLE zz_events_p202602 PARTITION OF zz_events FOR VALUES FROM ('2026-02-01') TO ('2026-03-01')")
	denied(t, d.Maint, "ALTER TABLE setting ADD COLUMN x int")
	denied(t, d.Maint, "DROP TABLE setting")
}

func TestAppPoolRefusesPrivilegedRoles(t *testing.T) {
	ctx, d := testContext(t), testdb.New(t)
	for name, dsn := range map[string]string{"admin": d.AdminDSN, "owner": d.OwnerDSN, "maint": d.MaintDSN} {
		pool, err := db.NewAppPool(ctx, dsn)
		if !errors.Is(err, db.ErrPrivilegedRole) {
			t.Errorf("%s: error = %v, want ErrPrivilegedRole", name, err)
		}
		if pool != nil {
			pool.Close()
		}
	}
	var user, path string
	if err := d.App.QueryRow(ctx, "SELECT current_user, current_setting('search_path')").Scan(&user, &path); err != nil {
		t.Fatal(err)
	}
	if user != db.RoleApp || path != "onm, public" {
		t.Errorf("app pool: user %q, search_path %q", user, path)
	}
}

func refused(t *testing.T, dsn, reason string) {
	t.Helper()
	pool, err := db.NewAppPool(testContext(t), dsn)
	if pool != nil {
		pool.Close()
	}
	if !errors.Is(err, db.ErrPrivilegedRole) || !strings.Contains(err.Error(), reason) {
		t.Errorf("error = %v, want ErrPrivilegedRole mentioning %q", err, reason)
	}
}

// SEC-075: a superuser must not pass by switching to onm_app after login.
func TestAppPoolRefusesSwitchedRole(t *testing.T) {
	d := testdb.New(t)
	for param, value := range map[string]string{"role": "onm_app", "options": "-c%20role%3Donm_app"} {
		separator := "?"
		if strings.Contains(d.AdminDSN, "?") {
			separator = "&"
		}
		refused(t, d.AdminDSN+separator+param+"="+value, param)
	}
	// The same switch made by a setting stored in the database: only
	// session_user shows it.
	allowed(t, d.Admin, `DO $$ BEGIN
		EXECUTE format('ALTER ROLE %I IN DATABASE %I SET role = %L', current_user, current_database(), 'onm_app');
	END $$`)
	refused(t, d.AdminDSN, "after logging in as")
}

// Rights that reach data or the server without any CREATE privilege.
func TestAppPoolRefusesDataAndOwnerRights(t *testing.T) {
	d := testdb.New(t)
	// Roles are cluster-wide, so the membership goes to a role of this test.
	for _, predefined := range []string{
		"pg_execute_server_program", "pg_read_server_files", "pg_write_server_files",
		"pg_read_all_data", "pg_write_all_data",
	} {
		role := d.Name + "_" + strings.TrimPrefix(predefined, "pg_")
		password := uuid.NewString()
		allowed(t, d.Admin, "CREATE ROLE "+role+" LOGIN PASSWORD '"+password+"' IN ROLE "+predefined)
		t.Cleanup(func() { allowed(t, d.Admin, "DROP ROLE "+role) })
		u, err := url.Parse(d.AppDSN)
		if err != nil {
			t.Fatal("cannot parse the app DSN")
		}
		u.User = url.UserPassword(role, password)
		refused(t, u.String(), predefined)
	}
	allowed(t, d.Admin, "CREATE TABLE onm.zz_owned (id int)")
	allowed(t, d.Admin, "ALTER TABLE onm.zz_owned OWNER TO onm_app")
	refused(t, d.AppDSN, "owns objects")
}

// 0001 takes temporary tables away from PUBLIC.
func TestMigrationRevokesTemporary(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	allowed(t, d.App, "CREATE TEMPORARY TABLE zz_before (id int)")
	if _, err := db.Migrate(ctx, d.Admin, "test", nil); err != nil {
		t.Fatal(err)
	}
	d.App.Reset()
	denied(t, d.App, "CREATE TEMPORARY TABLE zz_after (id int)")
}

// SEC-075: any way to run DDL disqualifies the application role.
func TestAppPoolRefusesDDLRights(t *testing.T) {
	ctx := testContext(t)
	for name, grant := range map[string]string{
		"public schema": "GRANT CREATE ON SCHEMA public TO PUBLIC",
		"onm schema":    "GRANT CREATE ON SCHEMA onm TO onm_app",
		"database":      "DO $$ BEGIN EXECUTE format('GRANT CREATE ON DATABASE %I TO onm_app', current_database()); END $$",
	} {
		d := testdb.New(t)
		allowed(t, d.Admin, grant)
		pool, err := db.NewAppPool(ctx, d.AppDSN)
		if !errors.Is(err, db.ErrPrivilegedRole) {
			t.Errorf("%s: error = %v, want ErrPrivilegedRole", name, err)
		}
		if pool != nil {
			pool.Close()
		}
	}
}

// A database upgraded from PostgreSQL 14 or earlier lets everyone create in
// public until 0001 revokes it.
func TestMigrationRevokesCreateOnPublic(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	allowed(t, d.Admin, "GRANT CREATE ON SCHEMA public TO PUBLIC")
	if _, err := db.Migrate(ctx, d.Admin, "test", nil); err != nil {
		t.Fatal(err)
	}
	denied(t, d.App, "CREATE TABLE public.x (id int)")
}

// AC-2: the SQL helper makes version 7 uuids that sort by creation time.
func TestUUIDv7SQL(t *testing.T) {
	ctx, d := testContext(t), testdb.New(t)
	var previous uuid.UUID
	for i := range 200 {
		before := time.Now().Add(-time.Minute)
		var id uuid.UUID
		var back bool
		// The sleep keeps two calls from falling into one 244 ns step.
		if err := d.App.QueryRow(ctx, `WITH g AS MATERIALIZED (SELECT onm.uuid_v7() AS id FROM pg_sleep(0.0001))
			SELECT id, id::text::uuid = id FROM g`).Scan(&id, &back); err != nil {
			t.Fatal(err)
		}
		// The first 48 bits are Unix milliseconds.
		at := time.UnixMilli(int64(binary.BigEndian.Uint64(id[:8]) >> 16))
		if !back || id.Version() != 7 || id.Variant() != uuid.RFC4122 {
			t.Fatalf("uuid %s: version %d, variant %v", id, id.Version(), id.Variant())
		}
		if at.Before(before) || at.After(time.Now().Add(time.Minute)) {
			t.Fatalf("uuid %s encodes %s", id, at)
		}
		if i > 0 && id.String() <= previous.String() {
			t.Fatalf("uuid %s does not sort after %s", id, previous)
		}
		previous = id
	}
}

// AC-2: application-generated version 7 uuids round-trip and sort by creation.
func TestUUIDv7Application(t *testing.T) {
	ctx, d := testContext(t), testdb.New(t)
	allowed(t, d.Owner, "CREATE TABLE zz_ids (id uuid PRIMARY KEY)")
	var made []string
	for range 100 {
		id, err := uuid.NewV7()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.App.Exec(ctx, "INSERT INTO zz_ids VALUES ($1)", id.String()); err != nil {
			t.Fatal(err)
		}
		made = append(made, id.String())
	}
	rows, err := d.App.Query(ctx, "SELECT id::text FROM zz_ids ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	read, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(read, made) {
		t.Error("ids read back differ from the creation order")
	}
}
