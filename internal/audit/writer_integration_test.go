//go:build integration

package audit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

func TestWriterConcurrentAppendAndRollback(t *testing.T) {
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
	if err := manager.Register("audit_record", partman.Monthly, 0, partman.Retention{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnsurePartitions(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	writer := audit.NewWriter(d.App)
	event := audit.Record{
		ActorType: "system", Action: "test.event", Outcome: "success",
		Details: json.RawMessage(`{"nested":{"password":"audit-canary"},"reason":"trial"}`),
	}
	if err := writer.Write(ctx, event); err != nil {
		t.Fatal(err)
	}
	tx, err := d.App.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := writer.WriteTx(ctx, tx, event); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	const workers = 4
	var group sync.WaitGroup
	for range workers {
		group.Go(func() {
			if err := writer.Write(ctx, event, event); err != nil {
				t.Errorf("append batch: %v", err)
			}
		})
	}
	group.Wait()

	query, err := d.App.Query(ctx, `SELECT seq, action, prev_hash, hash, details
		FROM onm.audit_record ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer query.Close()
	var seen int
	var lastSeq int64
	var tail []byte
	var sawGap bool
	for query.Next() {
		var seq int64
		var action string
		var prev, hash, details []byte
		if err := query.Scan(&seq, &action, &prev, &hash, &details); err != nil {
			t.Fatal(err)
		}
		if seen == 0 && action != "audit.genesis" {
			t.Errorf("first action = %s", action)
		}
		if seen > 0 && seq > lastSeq+1 {
			sawGap = true
		}
		if seq <= lastSeq || !bytes.Equal(prev, tail) || len(hash) != 32 {
			t.Fatalf("broken ordering or hash link at seq %d", seq)
		}
		if bytes.Contains(details, []byte("audit-canary")) {
			t.Fatal("unredacted audit detail")
		}
		tail, lastSeq = hash, seq
		seen++
	}
	if err := query.Err(); err != nil {
		t.Fatal(err)
	}
	if seen != 2+workers*2 || !sawGap {
		t.Errorf("found %d records and gap = %t", seen, sawGap)
	}
	security, err := registry.Security()
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Verify(ctx, d.App, security); err != nil {
		t.Fatalf("intact chain: %v", err)
	}
	if _, err := d.Maint.Exec(ctx, `UPDATE onm.audit_record SET details = '{}' WHERE seq = 2`); err != nil {
		t.Fatal(err)
	}
	if err := audit.Verify(ctx, d.App, security); !errors.Is(err, audit.ErrBrokenChain) {
		t.Fatalf("tampered chain: %v", err)
	}
}
