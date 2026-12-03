//go:build integration

package db_test

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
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
	allowed(t, d.Owner, "CREATE TABLE later (id int)")
	allowed(t, d.App, "INSERT INTO later VALUES (1)")
	allowed(t, d.Maint, "DELETE FROM later")
	denied(t, d.Maint, "INSERT INTO later VALUES (1)")
	denied(t, d.App, "DROP TABLE later")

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
	allowed(t, d.Owner, "CREATE TABLE events (at timestamptz NOT NULL) PARTITION BY RANGE (at)")
	allowed(t, d.Owner, "ALTER TABLE events OWNER TO onm_maint")
	allowed(t, d.Maint, "CREATE TABLE events_p202601 PARTITION OF events FOR VALUES FROM ('2026-01-01') TO ('2026-02-01')")
	allowed(t, d.App, "INSERT INTO events VALUES ('2026-01-15')")
	allowed(t, d.Owner, "ALTER TABLE events ADD COLUMN note text")
	allowed(t, d.Maint, "DROP TABLE events_p202601")
	denied(t, d.App, "CREATE TABLE events_p202602 PARTITION OF events FOR VALUES FROM ('2026-02-01') TO ('2026-03-01')")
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
	allowed(t, d.Owner, "CREATE TABLE ids (id uuid PRIMARY KEY)")
	var made []string
	for range 100 {
		id, err := uuid.NewV7()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.App.Exec(ctx, "INSERT INTO ids VALUES ($1)", id.String()); err != nil {
			t.Fatal(err)
		}
		made = append(made, id.String())
	}
	rows, err := d.App.Query(ctx, "SELECT id::text FROM ids ORDER BY id")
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
