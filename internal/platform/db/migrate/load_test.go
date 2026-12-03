package migrate

import (
	"bytes"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
)

func file(body string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(body)} }

func TestLoad(t *testing.T) {
	got, err := Load(fstest.MapFS{
		"0007_b_second.sql": file("-- +migrate Up\nSELECT 2;\n"),
		"0002_a_first.sql":  file("-- header\n\n-- +migrate Up\nSELECT 1;\n-- +migrate Down\nSELECT -1;\n"),
		"0009_c_index.sql":  file("-- +migrate NoTransaction\n-- +migrate Up\nCREATE INDEX CONCURRENTLY i ON t (c);\n"),
		"embed.go":          file("not a migration"),
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range got {
		names = append(names, m.String())
	}
	if want := []string{"0002_a_first", "0007_b_second", "0009_c_index"}; !slices.Equal(names, want) {
		t.Fatalf("order = %v, want %v", names, want)
	}
	if strings.TrimSpace(got[0].Up) != "SELECT 1;" || strings.TrimSpace(got[0].Down) != "SELECT -1;" {
		t.Errorf("sections = %q / %q", got[0].Up, got[0].Down)
	}
	if got[1].Down != "" || got[1].NoTransaction || !got[2].NoTransaction {
		t.Errorf("flags wrong: %+v %+v", got[1], got[2])
	}
}

func TestLoadRejects(t *testing.T) {
	const up = "-- +migrate Up\nSELECT 1;\n"
	cases := map[string]struct {
		fsys fstest.MapFS
		want string
	}{
		"bad name":          {fstest.MapFS{"1_x.sql": file(up)}, "name must be"},
		"upper case name":   {fstest.MapFS{"0001_X.sql": file(up)}, "name must be"},
		"version zero":      {fstest.MapFS{"0000_x.sql": file(up)}, "0001 or higher"},
		"duplicate version": {fstest.MapFS{"0001_a.sql": file(up), "0001_b.sql": file(up)}, "same version"},
		"no up":             {fstest.MapFS{"0001_a.sql": file("SELECT 1;")}, "missing"},
		"sql before up":     {fstest.MapFS{"0001_a.sql": file("SELECT 0;\n" + up)}, "SQL before"},
		"up twice":          {fstest.MapFS{"0001_a.sql": file(up + up)}, "must appear once"},
		"down before up":    {fstest.MapFS{"0001_a.sql": file("-- +migrate Down\nSELECT 1;\n" + up)}, "after Up"},
		"empty up":          {fstest.MapFS{"0001_a.sql": file("-- +migrate Up\n-- nothing\n")}, "Up section is empty"},
		"empty down":        {fstest.MapFS{"0001_a.sql": file(up + "-- +migrate Down\n")}, "Down section is empty"},
		"typo":              {fstest.MapFS{"0001_a.sql": file("-- +migrate NoTransacton\n" + up)}, "unknown directive"},
		"commit":            {fstest.MapFS{"0001_a.sql": file(up + "commit;\n")}, "transaction control"},
		"prepare":           {fstest.MapFS{"0001_a.sql": file(up + "prepare\n  transaction 'x';\n")}, "transaction control"},
		"no space":          {fstest.MapFS{"0001_a.sql": file(up + "--+migrate Down\nSELECT 2;\n")}, "unknown directive"},
		"spaced plus":       {fstest.MapFS{"0001_a.sql": file(up + "-- + migrate Down\nSELECT 2;\n")}, "unknown directive"},
		"capital":           {fstest.MapFS{"0001_a.sql": file(up + "-- +Migrate Down\nSELECT 2;\n")}, "unknown directive"},
		"joined word":       {fstest.MapFS{"0001_a.sql": file(up + "-- +migrateDown\nSELECT 2;\n")}, "unknown directive"},
		"misspelt":          {fstest.MapFS{"0001_a.sql": file(up + "-- +migrat Down\nSELECT 2;\n")}, "unknown directive"},
		"extra dash":        {fstest.MapFS{"0001_a.sql": file(up + "--- +migrate Down\nSELECT 2;\n")}, "unknown directive"},
		"no plus":           {fstest.MapFS{"0001_a.sql": file(up + "-- migrate Down\nSELECT 2;\n")}, "unknown directive"},
		"trailing marker":   {fstest.MapFS{"0001_a.sql": file(up + "SELECT 2; -- +migrate Down\n")}, "unknown directive"},
		"two statements":    {fstest.MapFS{"0001_a.sql": file("-- +migrate NoTransaction\n" + up + "SELECT 2;\n")}, "exactly one statement"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(c.fsys)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Load error = %v, want one containing %q", err, c.want)
			}
		})
	}
}

func TestStatements(t *testing.T) {
	cases := []struct {
		sql  string
		want int
	}{
		{"", 0},
		{"-- only; a comment\n/* and /* a nested; */ one; */", 0},
		{"SELECT 1", 1},
		{"SELECT 1; SELECT 2;", 2},
		{"SELECT ';', \"a;b\", 'it''s;'", 1},
		{`SELECT E'a\';b'`, 1},
		{`SELECT 'a\'; SELECT 2`, 2},
		{"DO $$ BEGIN PERFORM 1; END $$;", 1},
		{"CREATE FUNCTION f() RETURNS int AS $body$ SELECT 1; $$ ; $body$ LANGUAGE sql; SELECT 2", 2},
		{"SELECT $1; SELECT a$b$c; SELECT 3", 3},
	}
	for _, c := range cases {
		if got := statements(c.sql); len(got) != c.want {
			t.Errorf("statements(%q) = %d %q, want %d", c.sql, len(got), got, c.want)
		}
	}
}

func TestChecksumIgnoresLineEnds(t *testing.T) {
	lf := "-- +migrate Up\nSELECT 1;\n"
	a, errA := parse([]byte(lf))
	b, errB := parse([]byte(strings.ReplaceAll(lf, "\n", "\r\n")))
	c, errC := parse([]byte(lf + "-- changed\n"))
	if errA != nil || errB != nil || errC != nil {
		t.Fatal(errA, errB, errC)
	}
	if !bytes.Equal(a.Checksum, b.Checksum) {
		t.Error("CRLF changes the checksum")
	}
	if bytes.Equal(a.Checksum, c.Checksum) {
		t.Error("an edit does not change the checksum")
	}
}

func TestPending(t *testing.T) {
	files, err := Load(fstest.MapFS{
		"0001_a.sql": file("-- +migrate Up\nSELECT 1;"),
		"0004_b.sql": file("-- +migrate Up\nSELECT 4;"),
		"0006_c.sql": file("-- +migrate Up\nSELECT 6;"),
	})
	if err != nil {
		t.Fatal(err)
	}
	sum := func(i int) []byte { return files[i].Checksum }
	cases := []struct {
		name    string
		applied map[int][]byte
		env     string
		want    []int
		err     error
	}{
		{"empty database, gaps allowed", map[int][]byte{}, "prod", []int{1, 4, 6}, nil},
		{"up to date", map[int][]byte{1: sum(0), 4: sum(1), 6: sum(2)}, "prod", nil, nil},
		{"newer pending", map[int][]byte{1: sum(0)}, "", []int{4, 6}, nil},
		{"changed file", map[int][]byte{1: sum(1)}, "prod", nil, ErrChecksumMismatch},
		{"changed file in dev", map[int][]byte{1: sum(1)}, "dev", nil, ErrChecksumMismatch},
		{"out of order in prod", map[int][]byte{1: sum(0), 6: sum(2)}, "prod", nil, ErrOutOfOrder},
		{"out of order by default", map[int][]byte{1: sum(0), 6: sum(2)}, "", nil, ErrOutOfOrder},
		{"out of order in dev", map[int][]byte{1: sum(0), 6: sum(2)}, "dev", []int{4}, nil},
		{"out of order in test", map[int][]byte{1: sum(0), 6: sum(2)}, "test", []int{4}, nil},
		{"unknown applied in prod", map[int][]byte{1: sum(0), 4: sum(1), 6: sum(2), 7: sum(2)}, "prod", nil, ErrUnknownApplied},
		{"unknown applied in dev", map[int][]byte{1: sum(0), 4: sum(1), 6: sum(2), 7: sum(2)}, "dev", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := pending(files, c.applied, c.env)
			if !errors.Is(err, c.err) {
				t.Fatalf("error = %v, want %v", err, c.err)
			}
			var versions []int
			for _, m := range got {
				versions = append(versions, m.Version)
			}
			if !slices.Equal(versions, c.want) {
				t.Errorf("pending = %v, want %v", versions, c.want)
			}
		})
	}
	if _, err := pending(files, nil, "production"); err == nil {
		t.Error("an unknown environment is accepted")
	}
}

func TestEmbeddedMigrations(t *testing.T) {
	files, err := Load(migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 || files[0].String() != "0001_platform_init" {
		t.Fatalf("migrations = %v, want 0001_platform_init first", files)
	}
	if files[0].Down == "" || files[0].NoTransaction {
		t.Error("0001 must be transactional and have a down section")
	}
	onDisk, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil || len(onDisk) != len(files) {
		t.Errorf("embedded %d files, loaded %d (%v)", len(onDisk), len(files), err)
	}
}
