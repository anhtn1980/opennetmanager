package idempotency_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/api/idempotency"
	"github.com/anhtn1980/opennetmanager/internal/api/idempotency/store"
)

type row struct {
	hash     []byte
	status   int
	response []byte
	claim    time.Time
}

// memStore is an in-memory Store with the same claim semantics as the table.
type memStore struct {
	mu         sync.Mutex
	rows       map[string]row
	fail       error
	finishFail error
	abandoned  int
}

func (m *memStore) Begin(_ context.Context, principal, key string, hash []byte, now time.Time) (store.Entry, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return store.Entry{}, false, m.fail
	}
	if m.rows == nil {
		m.rows = map[string]row{}
	}
	if r, ok := m.rows[principal+"\x00"+key]; ok {
		return store.Entry{RequestHash: r.hash, Status: r.status, Response: r.response}, false, nil
	}
	m.rows[principal+"\x00"+key] = row{hash: hash, claim: now}
	return store.Entry{ClaimedAt: now}, true, nil
}

func (m *memStore) Finish(_ context.Context, principal, key string, claimedAt time.Time, status int, body []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.finishFail != nil {
		return m.finishFail
	}
	r := m.rows[principal+"\x00"+key]
	if !r.claim.Equal(claimedAt) {
		return io.ErrUnexpectedEOF
	}
	r.status, r.response = status, body
	m.rows[principal+"\x00"+key] = r
	return nil
}

func (m *memStore) Abandon(_ context.Context, principal, key string, claimedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.rows[principal+"\x00"+key]; r.status == 0 && r.claim.Equal(claimedAt) {
		delete(m.rows, principal+"\x00"+key)
		m.abandoned++
	}
	return nil
}

func problems(t *testing.T) *httpx.Problems {
	t.Helper()
	p, err := httpx.NewProblems(slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type harness struct {
	t     *testing.T
	h     http.Handler
	calls int
	store *memStore
}

func newHarness(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) *harness {
	t.Helper()
	hs := &harness{t: t, store: &memStore{}}
	opts := idempotency.Options{
		Store:    hs.store,
		Problems: problems(t),
		Principal: func(r *http.Request) (string, bool) {
			p := r.Header.Get("X-Test-Principal")
			return p, p != ""
		},
		Applies: func(r *http.Request) bool { return r.URL.Path != "/api/v1/me/tokens" },
	}
	hs.h = opts.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hs.calls++
		handler(w, r)
	}))
	return hs
}

func (hs *harness) post(principal, key, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if principal != "" {
		req.Header.Set("X-Test-Principal", principal)
	}
	if key != "" {
		req.Header.Set(idempotency.Header, key)
	}
	w := httptest.NewRecorder()
	hs.h.ServeHTTP(w, req)
	return w
}

func code(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &p)
	return p.Code
}

func created(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{"echo":` + string(bytes.TrimSpace(body)) + `}`))
}

func TestReplay(t *testing.T) {
	hs := newHarness(t, created)
	first := hs.post("user:a", "key-00000001", "/api/v1/scopes", `{"name":"lab","cidr":"10.0.0.0/24"}`)
	if first.Code != 201 || first.Header().Get(idempotency.ReplayedHeader) != "" {
		t.Fatalf("first: %d %v", first.Code, first.Header())
	}
	// Same value, other key order and spacing: the same request.
	again := hs.post("user:a", "key-00000001", "/api/v1/scopes", "{ \"cidr\": \"10.0.0.0/24\", \"name\": \"lab\" }")
	if again.Code != 201 || again.Header().Get(idempotency.ReplayedHeader) != "true" || hs.calls != 1 {
		t.Fatalf("replay: %d %v calls %d", again.Code, again.Header(), hs.calls)
	}
	// The stored copy is redacted and re-encoded: the same value, perhaps
	// with another key order.
	var a, b any
	_ = json.Unmarshal(first.Body.Bytes(), &a)
	_ = json.Unmarshal(again.Body.Bytes(), &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("replayed body %s, first %s", again.Body, first.Body)
	}
	if again.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("content type %q", again.Header().Get("Content-Type"))
	}
}

func TestMismatchAndScope(t *testing.T) {
	hs := newHarness(t, created)
	hs.post("user:a", "key-00000002", "/api/v1/scopes", `{"name":"lab"}`)
	if w := hs.post("user:a", "key-00000002", "/api/v1/scopes", `{"name":"other"}`); w.Code != 422 || code(t, w) != "idempotency-key-mismatch" {
		t.Fatalf("other body: %d %s", w.Code, w.Body)
	}
	if w := hs.post("user:a", "key-00000002", "/api/v1/jobs", `{"name":"lab"}`); w.Code != 422 {
		t.Fatalf("other path: %d %s", w.Code, w.Body)
	}
	// The key is scoped per principal.
	if w := hs.post("token:b", "key-00000002", "/api/v1/scopes", `{"name":"other"}`); w.Code != 201 || w.Header().Get(idempotency.ReplayedHeader) != "" {
		t.Fatalf("other principal: %d %v", w.Code, w.Header())
	}
	if hs.calls != 2 {
		t.Fatalf("calls %d", hs.calls)
	}
}

func TestInFlight(t *testing.T) {
	hs := newHarness(t, created)
	hs.store.rows = map[string]row{"user:a\x00key-00000003": {hash: idempotency.RequestHash("POST", "/api/v1/scopes", []byte(`{}`))}}
	if w := hs.post("user:a", "key-00000003", "/api/v1/scopes", `{}`); w.Code != 409 || code(t, w) != "idempotency-key-in-use" {
		t.Fatalf("in flight: %d %s", w.Code, w.Body)
	}
	if hs.calls != 0 {
		t.Fatal("the handler ran while the key was in use")
	}
}

func TestPassThrough(t *testing.T) {
	hs := newHarness(t, created)
	for name, w := range map[string]*httptest.ResponseRecorder{
		"no key":       hs.post("user:a", "", "/api/v1/scopes", `{}`),
		"no principal": hs.post("", "key-00000004", "/api/v1/scopes", `{}`),
		"secret once":  hs.post("user:a", "key-00000004", "/api/v1/me/tokens", `{}`),
	} {
		if w.Code != 201 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if len(hs.store.rows) != 0 {
		t.Fatalf("stored %v", hs.store.rows)
	}
	if w := hs.post("user:a", strings.Repeat("k", 129), "/api/v1/scopes", `{}`); w.Code != 400 {
		t.Fatalf("long key: %d", w.Code)
	}
}

func TestOnlySuccessIsKept(t *testing.T) {
	status := http.StatusUnprocessableEntity
	hs := newHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"code":"validation-failed"}`))
	})
	if w := hs.post("user:a", "key-00000005", "/api/v1/scopes", `{}`); w.Code != 422 {
		t.Fatalf("failure: %d", w.Code)
	}
	if len(hs.store.rows) != 0 {
		t.Fatal("a failed response was kept")
	}
	status = http.StatusInternalServerError
	hs.post("user:a", "key-00000005", "/api/v1/scopes", `{}`)
	if hs.calls != 2 || len(hs.store.rows) != 0 {
		t.Fatalf("calls %d rows %v", hs.calls, hs.store.rows)
	}

	// A panic releases the key too.
	panicky := newHarness(t, func(http.ResponseWriter, *http.Request) { panic("boom") })
	func() {
		defer func() { _ = recover() }()
		panicky.post("user:a", "key-00000006", "/api/v1/scopes", `{}`)
	}()
	if len(panicky.store.rows) != 0 {
		t.Fatal("a panic left the key claimed")
	}
}

func TestNoContentAndRedaction(t *testing.T) {
	hs := newHarness(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	hs.post("user:a", "key-00000007", "/api/v1/jobs/x/cancel", "")
	w := hs.post("user:a", "key-00000007", "/api/v1/jobs/x/cancel", "")
	if w.Code != 204 || w.Body.Len() != 0 || w.Header().Get(idempotency.ReplayedHeader) != "true" || hs.calls != 1 {
		t.Fatalf("no content replay: %d %q calls %d", w.Code, w.Body, hs.calls)
	}

	canary := "canary-" + strings.Repeat("z", 12)
	leaky := newHarness(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"1","password":"` + canary + `"}`))
	})
	leaky.post("user:a", "key-00000008", "/api/v1/credentials", `{}`)
	for _, r := range leaky.store.rows {
		if bytes.Contains(r.response, []byte(canary)) {
			t.Fatalf("stored body holds the secret: %s", r.response)
		}
	}
}

func TestStoreFailure(t *testing.T) {
	hs := newHarness(t, created)
	hs.store.fail = io.ErrUnexpectedEOF
	if w := hs.post("user:a", "key-00000009", "/api/v1/scopes", `{}`); w.Code != 500 || hs.calls != 0 {
		t.Fatalf("store down: %d calls %d", w.Code, hs.calls)
	}
	// A request that succeeded keeps its key even when its response cannot be
	// stored, so that a retry does not run it again.
	hs.store.fail, hs.store.finishFail = nil, io.ErrUnexpectedEOF
	if w := hs.post("user:a", "key-00000010", "/api/v1/scopes", `{}`); w.Code != 201 || hs.calls != 1 {
		t.Fatalf("finish failed: %d calls %d", w.Code, hs.calls)
	}
	if w := hs.post("user:a", "key-00000010", "/api/v1/scopes", `{}`); w.Code != 409 || hs.calls != 1 || hs.store.abandoned != 0 {
		t.Fatalf("retry after a failed finish: %d calls %d abandoned %d", w.Code, hs.calls, hs.store.abandoned)
	}
}
