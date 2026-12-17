//go:build integration

package store_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/api/idempotency/store"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

func hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

const principal = "user:0190a7f0-0000-7000-8000-000000000001"

func TestStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	s := store.New(db.App, store.Options{})
	now := time.Now().UTC().Truncate(time.Microsecond)

	first, claimed, err := s.Begin(ctx, principal, "key-1", hash("a"), now)
	if err != nil || !claimed || !first.ClaimedAt.Equal(now) {
		t.Fatalf("first claim: %+v %v %v", first, claimed, err)
	}
	e, claimed, err := s.Begin(ctx, principal, "key-1", hash("b"), now)
	if err != nil || claimed || e.Status != store.Pending || !bytes.Equal(e.RequestHash, hash("a")) {
		t.Fatalf("second claim: %+v %v %v", e, claimed, err)
	}
	if err := s.Finish(ctx, principal, "key-1", now.Add(time.Second), 201, nil); err == nil {
		t.Fatal("a row was finished under another claim")
	}
	if err := s.Finish(ctx, principal, "key-1", first.ClaimedAt, 201, []byte(`{"id":"x"}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(ctx, principal, "key-1", first.ClaimedAt, 201, nil); err == nil {
		t.Fatal("a finished row was finished again")
	}
	e, claimed, err = s.Begin(ctx, principal, "key-1", hash("a"), now.Add(time.Hour))
	if err != nil || claimed || e.Status != 201 || string(e.Response) != `{"id": "x"}` && string(e.Response) != `{"id":"x"}` {
		t.Fatalf("stored row: %+v %q %v %v", e, e.Response, claimed, err)
	}
	var expires time.Time
	if err := db.Owner.QueryRow(ctx, `SELECT expires_at FROM onm.api_idempotency WHERE key = 'key-1'`).Scan(&expires); err != nil || !expires.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("expires_at %v, want %v (%v)", expires, now.Add(24*time.Hour), err)
	}

	// After the window the key starts over.
	if _, claimed, err := s.Begin(ctx, principal, "key-1", hash("c"), now.Add(24*time.Hour)); err != nil || !claimed {
		t.Fatalf("claim after expiry: %v %v", claimed, err)
	}

	// A row left in flight longer than the lease is taken over by the same
	// request only; a fresh one is not taken over at all.
	old, claimed, _ := s.Begin(ctx, principal, "key-2", hash("a"), now)
	if !claimed {
		t.Fatal("claim key-2")
	}
	if _, claimed, _ := s.Begin(ctx, principal, "key-2", hash("a"), now.Add(time.Minute)); claimed {
		t.Fatal("an in-flight row was taken over within the lease")
	}
	if e, claimed, _ := s.Begin(ctx, principal, "key-2", hash("b"), now.Add(6*time.Minute)); claimed || !bytes.Equal(e.RequestHash, hash("a")) {
		t.Fatal("an abandoned in-flight row was taken over by another request")
	}
	taken, claimed, _ := s.Begin(ctx, principal, "key-2", hash("a"), now.Add(6*time.Minute))
	if !claimed {
		t.Fatal("an abandoned in-flight row was not taken over")
	}

	// The first claim, late, can neither finish nor release the new one.
	if err := s.Finish(ctx, principal, "key-2", old.ClaimedAt, 201, nil); err == nil {
		t.Fatal("a stale claim finished the row")
	}
	if err := s.Abandon(ctx, principal, "key-2", old.ClaimedAt); err != nil {
		t.Fatal(err)
	}
	if e, claimed, _ := s.Begin(ctx, principal, "key-2", hash("a"), now.Add(7*time.Minute)); claimed || e.Status != store.Pending {
		t.Fatalf("a stale claim released the row: %+v %v", e, claimed)
	}

	// Abandon frees an in-flight key and leaves a finished one alone.
	if err := s.Abandon(ctx, principal, "key-2", taken.ClaimedAt); err != nil {
		t.Fatal(err)
	}
	again, claimed, _ := s.Begin(ctx, principal, "key-2", hash("z"), now)
	if !claimed {
		t.Fatal("abandoned key not free")
	}
	if err := s.Finish(ctx, principal, "key-2", again.ClaimedAt, 200, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Abandon(ctx, principal, "key-2", again.ClaimedAt); err != nil {
		t.Fatal(err)
	}
	if e, claimed, _ := s.Begin(ctx, principal, "key-2", hash("z"), now); claimed || e.Status != 200 || e.Response != nil {
		t.Fatalf("finished row after abandon: %+v %v", e, claimed)
	}
}

func TestDeleteExpiredAsMaintenance(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	now := time.Now().UTC()
	app := store.New(db.App, store.Options{})
	for i, at := range []time.Time{now.Add(-48 * time.Hour), now.Add(-25 * time.Hour), now} {
		key := []string{"old-1", "old-2", "fresh"}[i]
		if _, _, err := app.Begin(ctx, principal, key, hash(key), at); err != nil {
			t.Fatal(err)
		}
	}
	n, err := store.New(db.Maint, store.Options{}).DeleteExpired(ctx, now)
	if err != nil || n != 2 {
		t.Fatalf("deleted %d, %v", n, err)
	}
	var left int
	if err := db.Owner.QueryRow(ctx, `SELECT count(*) FROM onm.api_idempotency`).Scan(&left); err != nil || left != 1 {
		t.Fatalf("left %d, %v", left, err)
	}
	// The maintenance role only reads and deletes.
	if _, _, err := store.New(db.Maint, store.Options{}).Begin(ctx, principal, "maint", hash("m"), now); err == nil {
		t.Fatal("onm_maint inserted a row")
	}
}

func TestConstraints(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	s := store.New(db.App, store.Options{})
	now := time.Now()
	for name, call := range map[string]func() error{
		"principal": func() error { _, _, err := s.Begin(ctx, "someone", "k", hash("a"), now); return err },
		"long key": func() error {
			_, _, err := s.Begin(ctx, principal, string(bytes.Repeat([]byte("k"), 129)), hash("a"), now)
			return err
		},
		"hash": func() error { _, _, err := s.Begin(ctx, principal, "k", []byte("short"), now); return err },
	} {
		if call() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
