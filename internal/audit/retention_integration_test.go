//go:build integration

package audit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

func TestRetentionAnchorsOnlyChainPrefix(t *testing.T) {
	for _, name := range []string{"prefix", "interleaved", "tampered"} {
		t.Run(name, func(t *testing.T) {
			testRetention(t, name)
		})
	}
}

func testRetention(t *testing.T, mode string) {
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
		if err != nil || mode != "interleaved" {
			return err
		}
		_, err = appendRecord(ctx, tx, old, prev, event)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if mode == "tampered" {
		if _, err := d.Maint.Exec(ctx, `UPDATE onm.audit_record SET details = '{"changed":true}'
			WHERE action = 'audit.genesis'`); err != nil {
			t.Fatal(err)
		}
	}
	result, err := manager.DropExpired(ctx, now)
	if mode == "tampered" {
		if !errors.Is(err, ErrBrokenChain) || len(result.Dropped) != 0 {
			t.Fatalf("tampered partition must be retained: %+v, err %v", result, err)
		}
		if err := verify(ctx, d.App); !errors.Is(err, ErrBrokenChain) {
			t.Fatalf("original evidence must remain: %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if mode == "interleaved" {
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
