//go:build integration

package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/schematest"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

var committed = filepath.Join("..", "..", "internal", "platform", "db", "schema")

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// The committed snapshots of this card are byte for byte what the tool writes
// from a freshly migrated database. A failure prints the generated file.
func TestRegenerationReproducesCommittedSnapshots(t *testing.T) {
	ctx, dir := testContext(t), t.TempDir()
	for _, table := range []string{"setting", "schema_migration"} {
		if err := run(ctx, []string{"-table", table, "-dir", dir}, io.Discard); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(dir, table+".json"))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(committed, table+".json"))
		if err != nil {
			t.Fatal(err)
		}
		// A later card may amend these tables; the files here describe 0001.
		if !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
			t.Errorf("%s.json differs from the generated file:\n%s", table, got)
		}
	}
}

// What a later card does when its migration adds to an earlier table.
func TestAmend(t *testing.T) {
	ctx, dir := testContext(t), t.TempDir()
	d := testdb.New(t)
	for _, sql := range []string{
		"CREATE TABLE amending (id uuid PRIMARY KEY)",
		"ALTER TABLE setting ADD CONSTRAINT fk_setting__updated_by FOREIGN KEY (updated_by) REFERENCES amending",
	} {
		if _, err := d.Owner.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"-table", "setting"},
		{"-table", "schema_migration"},
	} {
		data, err := os.ReadFile(filepath.Join(committed, args[1]+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, args[1]+".json"), data, 0o600); err != nil {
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
