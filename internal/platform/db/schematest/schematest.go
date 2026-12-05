// Package schematest compares the live catalogue of schema onm with the
// checked-in snapshots in internal/platform/db/schema (SPEC-001 §7 AC-1). See
// the README there.
package schematest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

// Schema is the PostgreSQL schema that is checked.
const Schema = "onm"

// Open returns a pool to read a catalogue from, and the function that releases
// it. It connects to dsn, an already migrated database; if dsn is empty it
// creates a throwaway database (see testdb) and releasing it drops it.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, func(), error) {
	if dsn != "" {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			// Not wrapped: the text of the cause may quote the DSN.
			return nil, nil, errors.New("invalid DSN")
		}
		return pool, pool.Close, nil
	}
	d, closeDB, err := testdb.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	return d.Admin, func() { _ = closeDB() }, nil
}

// Column is one column of a table.
type Column struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default,omitempty"`
	// Identity is "always" or "by default" for identity columns.
	Identity string `json:"identity,omitempty"`
	// Generated is true for generated columns; Default holds the expression.
	Generated bool `json:"generated,omitempty"`
}

// Constraint is a primary key, unique, check, foreign key or exclusion
// constraint.
type Constraint struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Definition string `json:"definition"`
}

// Index is one index, including those behind constraints.
type Index struct {
	Name       string `json:"name"`
	Definition string `json:"definition"`
}

// Table describes a table, or the objects another card added to it.
type Table struct {
	Name        string       `json:"table"`
	PartitionBy string       `json:"partition_by,omitempty"`
	Columns     []Column     `json:"columns,omitempty"`
	Constraints []Constraint `json:"constraints,omitempty"`
	Indexes     []Index      `json:"indexes,omitempty"`
}

// Snapshot is the content of one <table>.json file.
type Snapshot struct {
	Table
	// Amends lists objects that the card owning this file added to tables
	// owned by earlier cards, for example a foreign key that had to wait for
	// this table.
	Amends []Table `json:"amends,omitempty"`
}

// Tables returns the names of the tables of schema onm, without partitions.
func Tables(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT c.relname::text FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p') AND NOT c.relispartition
		ORDER BY 1`, Schema)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Dump reads one table of schema onm from the catalogue.
func Dump(ctx context.Context, pool *pgxpool.Pool, name string) (Table, error) {
	t := Table{Name: name}
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		// With only pg_catalog on the path, the server qualifies every other
		// name, whatever the connection settings are.
		if _, err := tx.Exec(ctx, "SET LOCAL search_path = pg_catalog"); err != nil {
			return err
		}
		var oid uint32
		err := tx.QueryRow(ctx, `SELECT c.oid, coalesce(pg_get_partkeydef(c.oid), '') FROM pg_class c
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = $1 AND c.relname = $2 AND c.relkind IN ('r', 'p')`, Schema, name).Scan(&oid, &t.PartitionBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("table %s.%s does not exist", Schema, name)
		}
		if err != nil {
			return err
		}
		if t.Columns, err = collect[Column](ctx, tx, `SELECT a.attname::text AS name,
			format_type(a.atttypid, a.atttypmod) AS type,
			NOT a.attnotnull AS nullable,
			coalesce(pg_get_expr(d.adbin, d.adrelid), '') AS "default",
			CASE a.attidentity WHEN 'a' THEN 'always' WHEN 'd' THEN 'by default' ELSE '' END AS identity,
			a.attgenerated <> '' AS generated
			FROM pg_attribute a LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
			WHERE a.attrelid = $1 AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, oid); err != nil {
			return err
		}
		if t.Constraints, err = collect[Constraint](ctx, tx, `SELECT conname::text AS name,
			CASE contype WHEN 'p' THEN 'primary_key' WHEN 'u' THEN 'unique' WHEN 'c' THEN 'check'
				WHEN 'f' THEN 'foreign_key' ELSE 'exclusion' END AS type,
			pg_get_constraintdef(oid) AS definition
			FROM pg_constraint WHERE conrelid = $1 AND contype IN ('p', 'u', 'c', 'f', 'x')
			ORDER BY conname COLLATE "C"`, oid); err != nil {
			return err
		}
		t.Indexes, err = collect[Index](ctx, tx, `SELECT c.relname::text AS name, pg_get_indexdef(i.indexrelid) AS definition
			FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
			WHERE i.indrelid = $1 ORDER BY c.relname COLLATE "C"`, oid)
		return err
	})
	return t, err
}

func collect[T any](ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[T])
}

// Load reads every *.json snapshot in dir, keyed by table name. The file name
// must be <table>.json.
func Load(dir string) (map[string]Snapshot, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	out := map[string]Snapshot{}
	for _, f := range files {
		s, err := ReadFile(f)
		if err != nil {
			return nil, err
		}
		if want := strings.TrimSuffix(filepath.Base(f), ".json"); s.Name != want {
			return nil, fmt.Errorf("%s: describes table %q, the file name says %q", f, s.Name, want)
		}
		out[s.Name] = s
	}
	return out, nil
}

// ReadFile reads one snapshot file.
func ReadFile(path string) (Snapshot, error) {
	var s Snapshot
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return s, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Encode writes s in the canonical file format.
func Encode(w io.Writer, s Snapshot) error {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	return e.Encode(s)
}

// Union builds the expected tables from the snapshots: each file's own table
// plus whatever other files add to it. A table that is only amended, or an
// object described twice, is an error.
func Union(snapshots map[string]Snapshot) (map[string]Table, error) {
	out := map[string]Table{}
	for name, s := range snapshots {
		t := s.Table
		t.Columns = slices.Clone(t.Columns)
		t.Constraints = slices.Clone(t.Constraints)
		t.Indexes = slices.Clone(t.Indexes)
		out[name] = t
	}
	var problems []error
	for _, from := range sortedKeys(snapshots) {
		for _, a := range snapshots[from].Amends {
			t, ok := out[a.Name]
			if !ok {
				problems = append(problems, fmt.Errorf("%s.json amends table %q, which has no snapshot", from, a.Name))
				continue
			}
			t.Columns = append(t.Columns, a.Columns...)
			t.Constraints = append(t.Constraints, a.Constraints...)
			t.Indexes = append(t.Indexes, a.Indexes...)
			out[a.Name] = t
		}
	}
	for _, name := range sortedKeys(out) {
		t := out[name]
		// A map keeps one entry per name, so a shorter map means a duplicate.
		if len(columns(t)) != len(t.Columns) {
			problems = append(problems, fmt.Errorf("table %s: a column is described more than once", name))
		}
		if len(constraints(t)) != len(t.Constraints) {
			problems = append(problems, fmt.Errorf("table %s: a constraint is described more than once", name))
		}
		if len(indexes(t)) != len(t.Indexes) {
			problems = append(problems, fmt.Errorf("table %s: an index is described more than once", name))
		}
	}
	return out, errors.Join(problems...)
}

// Diff returns one line per difference between the expected and the live
// tables, in a stable order. Column order is not compared.
func Diff(expected, live map[string]Table) []string {
	var out []string
	for _, name := range sortedKeys(live) {
		if _, ok := expected[name]; !ok {
			out = append(out, fmt.Sprintf("table %s: no snapshot; run: make db-schema-snapshot TABLE=%s", name, name))
		}
	}
	for _, name := range sortedKeys(expected) {
		want := expected[name]
		got, ok := live[name]
		if !ok {
			out = append(out, fmt.Sprintf("table %s: has a snapshot but is not in the database", name))
			continue
		}
		if want.PartitionBy != got.PartitionBy {
			out = append(out, fmt.Sprintf("table %s: partitioning: snapshot %q, database %q", name, want.PartitionBy, got.PartitionBy))
		}
		out = diffItems(out, name, "column", columns(want), columns(got))
		out = diffItems(out, name, "constraint", constraints(want), constraints(got))
		out = diffItems(out, name, "index", indexes(want), indexes(got))
	}
	return out
}

func diffItems(out []string, table, kind string, want, got map[string]string) []string {
	all := map[string]bool{}
	for n := range want {
		all[n] = true
	}
	for n := range got {
		all[n] = true
	}
	for _, n := range sortedKeys(all) {
		w, inWant := want[n]
		g, inGot := got[n]
		switch {
		case !inWant:
			out = append(out, fmt.Sprintf("table %s: %s %s is not in the snapshot: %s", table, kind, n, g))
		case !inGot:
			out = append(out, fmt.Sprintf("table %s: %s %s is missing in the database: %s", table, kind, n, w))
		case w != g:
			out = append(out, fmt.Sprintf("table %s: %s %s differs: snapshot %s, database %s", table, kind, n, w, g))
		}
	}
	return out
}

// Subtract returns the objects of t that are not in base, by name.
func Subtract(t, base Table) Table {
	out := Table{Name: t.Name}
	c, k, i := columns(base), constraints(base), indexes(base)
	for _, x := range t.Columns {
		if _, ok := c[x.Name]; !ok {
			out.Columns = append(out.Columns, x)
		}
	}
	for _, x := range t.Constraints {
		if _, ok := k[x.Name]; !ok {
			out.Constraints = append(out.Constraints, x)
		}
	}
	for _, x := range t.Indexes {
		if _, ok := i[x.Name]; !ok {
			out.Indexes = append(out.Indexes, x)
		}
	}
	return out
}

// Check compares the database with the snapshots in dir and returns the
// differences; none means they agree.
func Check(ctx context.Context, pool *pgxpool.Pool, dir string) ([]string, error) {
	snapshots, err := Load(dir)
	if err != nil {
		return nil, err
	}
	expected, err := Union(snapshots)
	if err != nil {
		return nil, err
	}
	names, err := Tables(ctx, pool)
	if err != nil {
		return nil, err
	}
	live := map[string]Table{}
	for _, n := range names {
		if live[n], err = Dump(ctx, pool, n); err != nil {
			return nil, err
		}
	}
	return Diff(expected, live), nil
}

func columns(t Table) map[string]string {
	m := map[string]string{}
	for _, c := range t.Columns {
		m[c.Name] = fmt.Sprintf("{type %s, nullable %t, default %q, identity %q, generated %t}", c.Type, c.Nullable, c.Default, c.Identity, c.Generated)
	}
	return m
}

func constraints(t Table) map[string]string {
	m := map[string]string{}
	for _, c := range t.Constraints {
		m[c.Name] = c.Type + " " + c.Definition
	}
	return m
}

func indexes(t Table) map[string]string {
	m := map[string]string{}
	for _, i := range t.Indexes {
		m[i.Name] = i.Definition
	}
	return m
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
