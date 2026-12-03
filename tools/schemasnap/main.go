// Command schemasnap writes the schema snapshot of a table to
// internal/platform/db/schema/<table>.json.
//
//	go run ./tools/schemasnap -table setting
//
// Without -dsn it applies the embedded migrations to a throwaway database (see
// internal/platform/db/testdb: ONM_TEST_DATABASE_URL, or Docker). With -dsn it
// reads an already migrated database.
//
// -amend <owner> records what a later migration added to a table owned by
// another card, in the "amends" section of <owner>.json:
//
//	go run ./tools/schemasnap -table setting -amend app_user
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/schematest"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "schemasnap:", err)
		os.Exit(1)
	}
}

var tableName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func run(ctx context.Context, args []string, stdout io.Writer) (err error) {
	flags := flag.NewFlagSet("schemasnap", flag.ContinueOnError)
	table := flags.String("table", "", "table of schema onm to dump (required)")
	amend := flags.String("amend", "", "record additions to -table in the snapshot of this table")
	dir := flags.String("dir", filepath.Join("internal", "platform", "db", "schema"), "snapshot directory")
	dsn := flags.String("dsn", "", "migrated database to read; empty means a throwaway database")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if !tableName.MatchString(*table) || (*amend != "" && (!tableName.MatchString(*amend) || *amend == *table)) || flags.NArg() > 0 {
		return errors.New("usage: schemasnap -table <name> [-amend <other table>] [-dir <dir>] [-dsn <url>]")
	}

	var pool *pgxpool.Pool
	if *dsn != "" {
		if pool, err = pgxpool.New(ctx, *dsn); err != nil {
			return errors.New("invalid -dsn")
		}
		defer pool.Close()
	} else {
		d, closeDB, err := testdb.Open(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = closeDB() }()
		pool = d.Admin
	}

	live, err := schematest.Dump(ctx, pool, *table)
	if err != nil {
		return err
	}
	snapshots, err := schematest.Load(*dir)
	if err != nil {
		return err
	}
	target := *table
	if *amend != "" {
		target = *amend
	}
	next, err := update(snapshots, live, target)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := schematest.Encode(&buf, next); err != nil {
		return err
	}
	path := filepath.Join(*dir, target+".json")
	if err := os.WriteFile(path, buf.Bytes(), fs.FileMode(0o644)); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "wrote", path)
	return nil
}

// update returns the new content of target.json given the live state of one
// table. If target is that table, its own objects are replaced, leaving out
// what other files add to it. Otherwise target's amendment of the table is
// replaced.
func update(snapshots map[string]schematest.Snapshot, live schematest.Table, target string) (schematest.Snapshot, error) {
	s, exists := snapshots[target]
	if target == live.Name {
		for name, other := range snapshots {
			if name == target {
				continue
			}
			for _, a := range other.Amends {
				if a.Name == live.Name {
					rest := schematest.Subtract(live, a)
					rest.PartitionBy = live.PartitionBy
					live = rest
				}
			}
		}
		s.Table = live
		return s, nil
	}
	if !exists {
		return s, fmt.Errorf("%s.json does not exist yet: dump table %s first", target, target)
	}
	// Everything the other files already describe.
	s.Amends = slices.DeleteFunc(slices.Clone(s.Amends), func(a schematest.Table) bool { return a.Name == live.Name })
	others := map[string]schematest.Snapshot{}
	for name, v := range snapshots {
		others[name] = v
	}
	others[target] = s
	known, err := schematest.Union(others)
	if err != nil {
		return s, err
	}
	base, ok := known[live.Name]
	if !ok {
		return s, fmt.Errorf("table %s has no snapshot to amend", live.Name)
	}
	added := schematest.Subtract(live, base)
	if len(added.Columns)+len(added.Constraints)+len(added.Indexes) > 0 {
		s.Amends = append(s.Amends, added)
	}
	return s, nil
}
