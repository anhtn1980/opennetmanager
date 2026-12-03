//go:build integration

package schematest_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/schematest"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

var snapshots = filepath.Join("..", "schema")

// AC-1: the migrated catalogue is exactly what the snapshots describe.
func TestSchemaMatchesSnapshots(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	d := testdb.New(t)
	diff, err := schematest.Check(ctx, d.Admin, snapshots)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff) > 0 {
		t.Errorf("schema differs from the snapshots:\n%s", strings.Join(diff, "\n"))
	}
	// The result must not depend on the search_path of the connection.
	diff, err = schematest.Check(ctx, d.App, snapshots)
	if err != nil || len(diff) > 0 {
		t.Errorf("through the app pool: %v %v", diff, err)
	}
}

func TestTableWithoutSnapshotFails(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	d := testdb.New(t)
	if _, err := d.Owner.Exec(ctx, "CREATE TABLE undocumented (id int)"); err != nil {
		t.Fatal(err)
	}
	diff, err := schematest.Check(ctx, d.Admin, snapshots)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff) != 1 || !strings.Contains(diff[0], "undocumented: no snapshot") {
		t.Errorf("diff = %q, want one missing snapshot", diff)
	}
}
