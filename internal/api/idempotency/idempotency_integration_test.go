//go:build integration

package idempotency_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/api/idempotency"
	"github.com/anhtn1980/opennetmanager/internal/api/idempotency/store"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

const user = "user:0190a7f0-0000-7000-8000-0000000000aa"

func middleware(t *testing.T, db *testdb.DB, handler http.HandlerFunc) http.Handler {
	t.Helper()
	opts := idempotency.Options{
		Store:     store.New(db.App, store.Options{}),
		Problems:  problems(t),
		Principal: func(*http.Request) (string, bool) { return user, true },
	}
	return opts.Middleware(handler)
}

func send(h http.Handler, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/discovery/runs", strings.NewReader(body))
	req.Header.Set(idempotency.Header, key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// TestConcurrentIdenticalRequests sends the same request many times at once:
// the handler runs exactly once, the others are refused as in use or get the
// replay (SPEC-005 D13).
func TestConcurrentIdenticalRequests(t *testing.T) {
	db := testdb.New(t)
	var calls atomic.Int32
	release := make(chan struct{})
	h := middleware(t, db, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		<-release
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"run_id":"r1"}`))
	})
	const n = 16
	var wg sync.WaitGroup
	results := make([]int, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i] = send(h, "concurrent-key-1", `{"scope_id":"s1"}`).Code
		}()
	}
	close(start)
	// Let every request reach the claim before the first one finishes.
	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Fatalf("handler ran %d times", calls.Load())
	}
	counts := map[int]int{}
	for _, c := range results {
		counts[c]++
	}
	if counts[http.StatusAccepted] < 1 || counts[http.StatusAccepted]+counts[http.StatusConflict] != n {
		t.Fatalf("answers %v", counts)
	}
	if w := send(h, "concurrent-key-1", `{"scope_id":"s1"}`); w.Code != 202 || w.Header().Get(idempotency.ReplayedHeader) != "true" {
		t.Fatalf("replay after the race: %d %v", w.Code, w.Header())
	}
	if w := send(h, "concurrent-key-1", `{"scope_id":"s2"}`); w.Code != 422 {
		t.Fatalf("other body: %d", w.Code)
	}
}

// TestSecretCanary proves that a secret in a response body never reaches the
// table (SEC-023).
func TestSecretCanary(t *testing.T) {
	db := testdb.New(t)
	canary := "onm-canary-" + strings.Repeat("q", 20)
	h := middleware(t, db, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"c1","secret":"` + canary + `","nested":{"api_key":"` + canary + `"}}`))
	})
	if w := send(h, "canary-key-01", `{}`); w.Code != 201 {
		t.Fatalf("status %d", w.Code)
	}
	var leaked, rows int
	ctx := context.Background()
	if err := db.Owner.QueryRow(ctx, `SELECT count(*) FILTER (WHERE response::text LIKE '%' || $1 || '%'), count(*) FROM onm.api_idempotency`, canary).Scan(&leaked, &rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || leaked != 0 {
		t.Fatalf("rows %d, rows with the canary %d", rows, leaked)
	}
}
