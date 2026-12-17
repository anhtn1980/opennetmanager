//go:build contract

package secrets_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/app"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

// logBuffer collects the structured log of the server under test.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.Clone(b.buf.Bytes())
}

// server is the production application on a private database, with the
// default registry (real authentication, authorisation, step-up and
// idempotency) and a structured log that the test can read.
type server struct {
	t    *testing.T
	h    http.Handler
	db   *testdb.DB
	logs *logBuffer
}

func newServer(t *testing.T, before func(ctx context.Context, db *testdb.DB)) *server {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	db := testdb.New(t)
	if before != nil {
		before(ctx, db)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(keyFile, key, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Env:     config.EnvTest,
		DataDir: t.TempDir(),
		Listen:  config.Listen{HTTPS: "127.0.0.1:0", Management: "127.0.0.1:0"},
		HTTP:    config.HTTP{ShutdownTimeout: 3 * time.Second},
		Database: config.Database{
			Owner: config.DSN{Value: config.NewSecret(db.OwnerDSN)},
			App:   config.DSN{Value: config.NewSecret(db.AppDSN)},
			Maint: config.DSN{Value: config.NewSecret(db.MaintDSN)},
		},
		Session:   config.Session{IdleTimeout: 45 * time.Minute, AbsoluteTimeout: 8 * time.Hour},
		MasterKey: config.MasterKey{File: keyFile},
		TLS:       config.TLS{Hosts: []string{"localhost"}},
	}
	logs := new(logBuffer)
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	a, err := app.New(ctx, app.Deps{Config: cfg, Logger: logger}, app.Options{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return &server{t: t, h: a.Handler(), db: db, logs: logs}
}

// call is one request. cookie is a session id, bearer an API token.
type call struct {
	method, path, body, cookie, bearer string
	// from is the client address; empty means the default test client.
	from string
}

// do sends in through the whole handler chain.
func (s *server) do(in call) *httptest.ResponseRecorder {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 10*time.Second)
	defer cancel()
	var body io.Reader
	if in.body != "" {
		body = strings.NewReader(in.body)
	}
	req := httptest.NewRequestWithContext(ctx, in.method, in.path, body)
	req.RemoteAddr = "192.0.2.39:39000"
	if in.from != "" {
		req.RemoteAddr = in.from
	}
	if in.body != "" {
		req.Header.Set("Content-Type", "application/json")
		if in.method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	if in.method != http.MethodGet {
		req.Header.Set("X-ONM-Request", "1")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	switch in.method {
	case http.MethodPost:
		req.Header.Set("Idempotency-Key", uuid.NewString())
	case http.MethodPatch, http.MethodPut, http.MethodDelete:
		// A stale tag passes the precondition-required check, so the request
		// reaches the handler (which then answers 404 or 412).
		req.Header.Set("If-Match", `"contract-test"`)
	}
	if in.cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-onm_session", Value: in.cookie})
	}
	if in.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+in.bearer)
	}
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, req)
	return w
}

func jsonBody(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func expect(t *testing.T, w *httptest.ResponseRecorder, status int, what string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("%s: status %d, want %d, body %s", what, w.Code, status, w.Body)
	}
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", w.Body, err)
	}
	return out
}

// sessionCookie returns the session id set by w.
func sessionCookie(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	r := w.Result()
	defer r.Body.Close()
	for _, c := range r.Cookies() {
		if c.Name == "__Host-onm_session" && c.Value != "" && c.MaxAge >= 0 {
			return c.Value
		}
	}
	t.Fatalf("no session cookie in %v", w.Header().Values("Set-Cookie"))
	return ""
}
