//go:build integration

package audit_test

import (
	"context"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

func TestAuditMigrationPrivileges(t *testing.T) {
	d := testdb.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	for _, check := range []struct {
		privilege string
		allowed   bool
	}{
		{"SELECT", true},
		{"INSERT", true},
		{"UPDATE", false},
		{"DELETE", false},
		{"TRUNCATE", false},
	} {
		var allowed bool
		err := d.App.QueryRow(ctx,
			"SELECT has_table_privilege(current_user, 'onm.audit_record', $1)", check.privilege).Scan(&allowed)
		if err != nil {
			t.Fatal(err)
		}
		if allowed != check.allowed {
			t.Errorf("onm_app privilege %s = %t, want %t", check.privilege, allowed, check.allowed)
		}
	}

	var owner string
	if err := d.Maint.QueryRow(ctx, `SELECT pg_get_userbyid(relowner)
		FROM pg_class WHERE oid = 'onm.audit_record'::regclass`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != "onm_maint" {
		t.Errorf("audit table owner = %q, want onm_maint", owner)
	}

	var sequenceAllowed bool
	if err := d.Maint.QueryRow(ctx, `SELECT has_sequence_privilege(
		current_user, 'onm.audit_record_seq', 'USAGE')`).Scan(&sequenceAllowed); err != nil {
		t.Fatal(err)
	}
	if !sequenceAllowed {
		t.Error("onm_maint cannot allocate a sequence value for a retention anchor")
	}

	registry, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	manager, err := partman.New(d.Maint, registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.RegisterPartitions(manager); err != nil {
		t.Fatal(err)
	}
	partitions, err := manager.EnsurePartitions(ctx, time.Now())
	if err != nil || len(partitions) == 0 {
		t.Fatalf("create audit partitions: %v, %v", partitions, err)
	}
	for _, privilege := range []string{"UPDATE", "DELETE", "TRUNCATE"} {
		var allowed bool
		if err := d.App.QueryRow(ctx, "SELECT has_table_privilege(current_user, $1, $2)",
			"onm."+partitions[0].Name, privilege).Scan(&allowed); err != nil {
			t.Fatal(err)
		}
		if allowed {
			t.Errorf("onm_app can %s a named audit partition", privilege)
		}
	}
}
