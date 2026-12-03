//go:build integration

package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/schematest"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

var committed = filepath.Join("..", "..", "internal", "platform", "db", "schema")

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// copySnapshots returns a temporary copy of every snapshot in from.
func copySnapshots(t *testing.T, from string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(from, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no snapshots in %s (%v)", from, err)
	}
	dir := t.TempDir()
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(f)), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// checkRegeneration dumps the tables of this card over a copy of the snapshots
// in from and expects them unchanged. What later cards added to these tables is
// in the "amends" sections of their own files and must be left out. dsn may be
// empty. A failure prints the generated file.
func checkRegeneration(t *testing.T, from, dsn string) {
	t.Helper()
	ctx, dir := testContext(t), copySnapshots(t, from)
	for _, table := range []string{"setting", "schema_migration"} {
		if err := run(ctx, []string{"-table", table, "-dir", dir, "-dsn", dsn}, io.Discard); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(dir, table+".json"))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(from, table+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
			t.Errorf("%s.json differs from the generated file:\n%s", table, got)
		}
	}
}

// The committed snapshots of this card are byte for byte what the tool writes
// from a freshly migrated database.
func TestRegenerationReproducesCommittedSnapshots(t *testing.T) {
	checkRegeneration(t, committed, "")
}

// Stands for a later card whose migration adds to setting: the checks of this
// card must keep passing once it has recorded the addition in its own file.
func TestRegenerationWithLaterMigrations(t *testing.T) {
	ctx, d := testContext(t), testdb.New(t)
	fsys := fstest.MapFS{"9001_zz_future.sql": &fstest.MapFile{Data: []byte(`-- +migrate Up
CREATE TABLE zz_future (id uuid PRIMARY KEY);
ALTER TABLE setting ADD COLUMN zz_note text;
ALTER TABLE setting ADD CONSTRAINT fk_setting__zz_future FOREIGN KEY (updated_by) REFERENCES zz_future;
CREATE INDEX ix_setting__zz_note ON setting (zz_note);`)}}
	// Env "test" accepts the embedded versions that fsys does not contain.
	if _, err := migrate.Up(ctx, d.Admin, fsys, migrate.Options{Env: "test"}); err != nil {
		t.Fatal(err)
	}
	dir := copySnapshots(t, committed)
	for _, args := range [][]string{{"-table", "zz_future"}, {"-table", "setting", "-amend", "zz_future"}} {
		if err := run(ctx, append(args, "-dir", dir, "-dsn", d.AdminDSN), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	diff, err := schematest.Check(ctx, d.Admin, dir)
	if err != nil || len(diff) != 0 {
		t.Fatalf("diff = %q, error = %v", diff, err)
	}
	checkRegeneration(t, dir, d.AdminDSN)
}

// What a later card does when its migration adds to an earlier table. Only 0001
// is applied, so that later migrations do not change what this test sees.
func TestAmend(t *testing.T) {
	ctx, dir := testContext(t), t.TempDir()
	d := testdb.NewEmpty(t)
	const first = "0001_platform_init.sql"
	data, err := migrations.FS.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrate.Up(ctx, d.Admin, fstest.MapFS{first: &fstest.MapFile{Data: data}}, migrate.Options{Env: "test"}); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"setting", "schema_migration"} {
		if err := run(ctx, []string{"-table", table, "-dir", dir, "-dsn", d.AdminDSN}, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	for _, sql := range []string{
		"CREATE TABLE amending (id uuid PRIMARY KEY)",
		"ALTER TABLE setting ADD CONSTRAINT fk_setting__updated_by FOREIGN KEY (updated_by) REFERENCES amending",
	} {
		if _, err := d.Owner.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"-table", "amending"},
		{"-table", "setting", "-amend", "amending"},
		// Dumping the amended table again must leave the addition where it is.
		{"-table", "setting"},
	} {
		if err := run(ctx, append(args, "-dir", dir, "-dsn", d.AdminDSN), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	diff, err := schematest.Check(ctx, d.Admin, dir)
	if err != nil || len(diff) != 0 {
		t.Fatalf("diff = %q, error = %v", diff, err)
	}
	s, err := schematest.ReadFile(filepath.Join(dir, "amending.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Amends) != 1 || len(s.Amends[0].Constraints) != 1 || s.Amends[0].Constraints[0].Name != "fk_setting__updated_by" {
		t.Errorf("amends = %+v", s.Amends)
	}
}
