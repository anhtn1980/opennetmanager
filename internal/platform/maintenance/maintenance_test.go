package maintenance

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

func TestNewRefusesBadOptions(t *testing.T) {
	run := func(context.Context, time.Time) (int64, error) { return 0, nil }
	pool := &pgxpool.Pool{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for name, o := range map[string]Options{
		"no pool":        {Logger: log, Tasks: []Task{{"a", run}}},
		"no logger":      {Locks: pool, Tasks: []Task{{"a", run}}},
		"empty name":     {Locks: pool, Logger: log, Tasks: []Task{{"", run}}},
		"name with tab":  {Locks: pool, Logger: log, Tasks: []Task{{"a\tb", run}}},
		"no func":        {Locks: pool, Logger: log, Tasks: []Task{{"a", nil}}},
		"duplicate":      {Locks: pool, Logger: log, Tasks: []Task{{"a", run}, {"a", run}}},
		"negative timer": {Locks: pool, Logger: log, Interval: -time.Second},
	} {
		reg, err := metrics.New()
		if err != nil {
			t.Fatal(err)
		}
		o.Metrics = reg
		if _, err := New(o); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLockKeyIsStableAndDistinct(t *testing.T) {
	first := LockKey("sessions")
	if LockKey("sessions") != first {
		t.Error("the key of a task changes")
	}
	seen := map[int64]string{}
	for _, name := range []string{"partitions", "idempotency_keys", "sessions"} {
		k := LockKey(name)
		if other, ok := seen[k]; ok {
			t.Errorf("%s and %s share a lock key", name, other)
		}
		seen[k] = name
	}
	// The partition manager holds its own lock while it changes a table; the
	// task lock must not be the same key.
	if LockKey("partitions") == partman.LockKey {
		t.Error("the partitions task uses the partition manager's lock key")
	}
}

func TestStopBeforeStart(t *testing.T) {
	if err := (&Runner{}).Stop(context.Background()); err != nil {
		t.Errorf("Stop without Start: %v", err)
	}
}
