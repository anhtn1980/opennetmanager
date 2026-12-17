//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/history"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

// The wired tasks run with the roles and grants of the real database: the
// deletes on onm_maint, the locks on onm_app.
func TestMaintenanceTasksRunOnTheMaintenancePool(t *testing.T) {
	if _, ok := defaults.backgrounds["maintenance"]; !ok {
		t.Fatal("the maintenance loop is not registered")
	}
	d := testdb.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	reg, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	parts, err := partman.New(d.Maint, reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.RegisterPartitions(parts); err != nil {
		t.Fatal(err)
	}
	if err := history.RegisterPartitions(parts); err != nil {
		t.Fatal(err)
	}
	bd := BackgroundDeps{
		Deps:       Deps{App: d.App, Metrics: reg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
		Partitions: parts, Maint: d.Maint,
	}
	tasks := maintenanceTasks(bd)
	names := []string{"partitions", "idempotency_keys", "sessions"}
	if len(tasks) != len(names) {
		t.Fatalf("tasks: %d", len(tasks))
	}
	for i, task := range tasks {
		if task.Name != names[i] {
			t.Errorf("task %d is %q, want %q", i, task.Name, names[i])
		}
		if _, err := task.Run(ctx, time.Now()); err != nil {
			t.Errorf("%s: %v", task.Name, err)
		}
	}
	if missing, err := parts.Check(ctx, time.Now()); err != nil || len(missing) != 0 {
		t.Errorf("partitions missing after the run: %v, %v", missing, err)
	}

	if err := startMaintenance(ctx, bd); err != nil {
		t.Fatal(err)
	}
	if err := startMaintenance(ctx, bd); err == nil {
		t.Error("a second start was accepted")
	}
	if err := stopMaintenance(ctx, bd); err != nil {
		t.Fatal(err)
	}
	if err := stopMaintenance(ctx, bd); err != nil {
		t.Errorf("a second stop: %v", err)
	}
}
