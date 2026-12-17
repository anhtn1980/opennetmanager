package app

import (
	"context"
	"errors"
	"sync"

	"github.com/anhtn1980/opennetmanager/internal/api/idempotency/store"
	authstore "github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/platform/maintenance"
)

// The maintenance loop (CARD-M1-31, OQ-M1-16): partitions, expired idempotency
// keys and expired sessions, once at start and then hourly. The deletes run on
// the maintenance pool (ADR-018); the advisory locks are taken on the
// application pool, so that the two maintenance connections stay free for the
// work and for the readiness check.
func init() { RegisterBackground("maintenance", startMaintenance, stopMaintenance) }

// maintenanceRunners holds the runner of each application, keyed by its
// metrics registry, between the start and stop hooks.
var maintenanceRunners sync.Map // *metrics.Registry -> *maintenance.Runner

func maintenanceTasks(d BackgroundDeps) []maintenance.Task {
	keys := store.New(d.Maint, store.Options{})
	sessions := authstore.New(d.Maint)
	return []maintenance.Task{
		maintenance.Partitions(d.Partitions, maintenance.PoolNow(d.Maint)),
		{Name: "idempotency_keys", Run: keys.DeleteExpired},
		{Name: "sessions", Run: sessions.DeleteExpiredSessions},
	}
}

func startMaintenance(ctx context.Context, d BackgroundDeps) error {
	if d.Maint == nil || d.Partitions == nil {
		return errors.New("maintenance: the maintenance pool and the partition manager are required")
	}
	r, err := maintenance.New(maintenance.Options{
		Locks: d.App, Metrics: d.Metrics, Logger: d.Logger, Tasks: maintenanceTasks(d),
	})
	if err != nil {
		return err
	}
	if _, loaded := maintenanceRunners.LoadOrStore(d.Metrics, r); loaded {
		return errors.New("maintenance: already started")
	}
	return r.Start(ctx)
}

func stopMaintenance(ctx context.Context, d BackgroundDeps) error {
	r, ok := maintenanceRunners.LoadAndDelete(d.Metrics)
	if !ok {
		return nil
	}
	return r.(*maintenance.Runner).Stop(ctx)
}
