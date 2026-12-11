//go:build integration

package audit

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

func TestRetentionAnchorsOnlyChainPrefix(t *testing.T) {
	for _, interleaved := range []bool{false, true} {
		name := "prefix"
		if interleaved {
			name = "interleaved"
		}
		t.Run(name, func(t *testing.T) {
			testRetention(t, interleaved)
		})
	}
}

func testRetention(t *testing.T, interleaved bool) {
	t.Helper()
	d := testdb.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	registry, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	manager, err := partman.New(d.Maint, registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := RegisterPartitions(manager); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	year, month, _ := now.Date()
	old := time.Date(year, month-15, 15, 0, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{old, now} {
		if _, err := manager.EnsurePartitions(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
		if err := lockAppend(ctx, tx); err != nil {
			return err
		}
		event := Record{ActorType: "system", Action: genesisAction, Outcome: "success", Details: []byte("{}")}
		prev, err := appendRecord(ctx, tx, old, nil, event)
		if err != nil {
			return err
		}
		event.Action = "test.event"
		prev, err = appendRecord(ctx, tx, now, prev, event)
		if err != nil || !interleaved {
			return err
		}
		_, err = appendRecord(ctx, tx, old, prev, event)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	result, err := manager.DropExpired(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if interleaved {
		if len(result.Dropped) != 0 || len(result.Deferred) != 1 {
			t.Fatalf("interleaved partition should be retained: %+v", result)
		}
	} else if len(result.Dropped) == 0 || len(result.Deferred) != 0 {
		t.Fatalf("oldest partition should be dropped: %+v", result)
	}
	if err := verify(ctx, d.App); err != nil {
		t.Fatalf("chain after retention: %v", err)
	}
}
