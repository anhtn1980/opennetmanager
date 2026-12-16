//go:build integration

package authz

import (
	"slices"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

func TestSeedRolesMatchPermissionCatalogue(t *testing.T) {
	db := testdb.New(t)
	table, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string][]string{}
	for name, entry := range table.catalogue {
		for _, role := range entry.Roles {
			if role != "anonymous" {
				expected[role] = append(expected[role], name)
			}
		}
	}
	rows, err := db.App.Query(t.Context(), "SELECT key, permissions FROM onm.role")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var role string
		var permissions []string
		if err := rows.Scan(&role, &permissions); err != nil {
			t.Fatal(err)
		}
		want, ok := expected[role]
		slices.Sort(want)
		slices.Sort(permissions)
		if !ok || !slices.Equal(permissions, want) {
			t.Errorf("%s permissions %v, want %v", role, permissions, want)
		}
		delete(expected, role)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(expected) != 0 {
		t.Errorf("missing seeded roles: %v", expected)
	}
}
