package schematest

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func table(name string, columns ...string) Table {
	t := Table{Name: name}
	for _, c := range columns {
		t.Columns = append(t.Columns, Column{Name: c, Type: "text"})
	}
	return t
}

// A DSN that cannot be parsed is refused without being quoted back.
func TestOpenInvalidDSN(t *testing.T) {
	pool, release, err := Open(context.Background(), "postgres://user:not-a-real-password@host:notaport/db")
	if err == nil || pool != nil || release != nil {
		t.Fatalf("pool = %v, error = %v", pool, err)
	}
	if strings.Contains(err.Error(), "not-a-real-password") {
		t.Errorf("error quotes the DSN: %v", err)
	}
}

// The committed files must parse, combine and be in the canonical format.
func TestCommittedSnapshots(t *testing.T) {
	snapshots, err := Load(filepath.Join("..", "schema"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"setting", "schema_migration"} {
		if _, ok := snapshots[name]; !ok {
			t.Errorf("no snapshot of %s", name)
		}
	}
	if _, err := Union(snapshots); err != nil {
		t.Error(err)
	}
	for name, s := range snapshots {
		var b bytes.Buffer
		if err := Encode(&b, s); err != nil {
			t.Fatal(err)
		}
		onDisk, err := os.ReadFile(filepath.Join("..", "schema", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.ReplaceAll(string(onDisk), "\r\n", "\n") != b.String() {
			t.Errorf("%s.json is not in the canonical format", name)
		}
	}
}

func TestLoadRejects(t *testing.T) {
	for name, body := range map[string]string{
		"wrong name":    `{"table": "other"}`,
		"unknown field": `{"table": "t", "colums": []}`,
		"not json":      `{`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "t.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUnion(t *testing.T) {
	got, err := Union(map[string]Snapshot{
		"a": {Table: table("a", "id")},
		"b": {Table: table("b", "id"), Amends: []Table{table("a", "b_id")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got["a"].Columns) != 2 || len(got["b"].Columns) != 1 {
		t.Errorf("union = %+v", got)
	}
	for name, s := range map[string]map[string]Snapshot{
		"amends a missing table": {"b": {Table: table("b"), Amends: []Table{table("a", "x")}}},
		"described twice":        {"a": {Table: table("a", "id")}, "b": {Table: table("b"), Amends: []Table{table("a", "id")}}},
	} {
		if _, err := Union(s); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDiff(t *testing.T) {
	base := Table{
		Name:        "a",
		Columns:     []Column{{Name: "id", Type: "uuid"}, {Name: "n", Type: "text", Nullable: true}},
		Constraints: []Constraint{{Name: "ck_a", Type: "check", Definition: "CHECK (n <> '')"}},
		Indexes:     []Index{{Name: "a_pkey", Definition: "x"}},
	}
	reordered := base
	reordered.Columns = []Column{base.Columns[1], base.Columns[0]}
	if d := Diff(map[string]Table{"a": base}, map[string]Table{"a": reordered}); len(d) != 0 {
		t.Errorf("column order matters: %v", d)
	}
	changed := base
	changed.Columns = []Column{{Name: "id", Type: "uuid", Default: "onm.uuid_v7()"}, {Name: "extra", Type: "text"}}
	changed.Constraints = nil
	got := Diff(
		map[string]Table{"a": base, "gone": {Name: "gone"}},
		map[string]Table{"a": changed, "new": {Name: "new"}},
	)
	want := []string{
		"table new: no snapshot",
		"column extra is not in the snapshot",
		"column id differs",
		"column n is missing",
		"constraint ck_a is missing",
		"table gone: has a snapshot but is not in the database",
	}
	if len(got) != len(want) {
		t.Fatalf("diff = %q", got)
	}
	for i := range want {
		if !strings.Contains(got[i], want[i]) {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSubtract(t *testing.T) {
	got := Subtract(table("a", "id", "b_id"), table("a", "id"))
	if len(got.Columns) != 1 || got.Columns[0].Name != "b_id" {
		t.Errorf("subtract = %+v", got)
	}
}
