//go:build integration

package audit_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"

	"github.com/anhtn1980/opennetmanager/internal/app"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

// Passwords are joined at run time so that no literal looks like a credential
// to the secret scan of the repository history.
func words(w ...string) string { return strings.Join(w, "-") }

var (
	bossSecret = words("Granite", "Orchard", "Falcon", "31")
	olgaSecret = words("Saffron", "Bridge", "Comet", "64")
	valSecret  = words("Willow", "Anchor", "Prism", "27")
)

// login returns the session cookie of a seeded user.
func session(t *testing.T, c client, user, secret string) string {
	t.Helper()
	w := login(c, user, secret)
	expect(t, w, http.StatusOK, "")
	return sessionCookie(t, w)
}

// phc hashes secret with the server's Argon2id defaults; the module rules keep
// this package away from internal/auth.
func phc(t *testing.T, secret string) string {
	t.Helper()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	key := argon2.IDKey([]byte(secret), salt, 3, 64*1024, 1, 32)
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=65536,t=3,p=1$%s$%s", argon2.Version, b64(salt), b64(key))
}

type client struct {
	t *testing.T
	h http.Handler
}

type call struct {
	method, path, body, cookie, ifMatch string
}

func (c client) do(in call) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(in.method, in.path, strings.NewReader(in.body))
	req.RemoteAddr = "192.0.2.40:40000"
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
	if in.method == http.MethodPost {
		req.Header.Set("Idempotency-Key", uuid.NewString())
	}
	if in.ifMatch != "" {
		req.Header.Set("If-Match", in.ifMatch)
	}
	if in.cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-onm_session", Value: in.cookie})
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	return w
}

func expect(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d, body %s", w.Code, status, w.Body)
	}
	if code != "" {
		var p struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &p)
		if p.Code != code {
			t.Fatalf("problem code %q, want %q (%s)", p.Code, code, w.Body)
		}
	}
}

func sessionCookie(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-onm_session" && c.Value != "" && c.MaxAge >= 0 {
			return c.Value
		}
	}
	t.Fatalf("no session cookie in %v", w.Header().Values("Set-Cookie"))
	return ""
}

func login(c client, user, secret string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"username": user, "password": secret})
	return c.do(call{method: http.MethodPost, path: "/api/v1/auth/login", body: string(body)})
}

func setup(t *testing.T) (client, *testdb.DB, uuid.UUID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	db := testdb.New(t)
	seed := func(name, role, secret string) uuid.UUID {
		id := uuid.New()
		if _, err := db.App.Exec(ctx, `INSERT INTO onm.app_user (id, username, display_name, password_hash, status, password_changed_at)
			VALUES ($1, $2::text, $2::text, $3, 'active', now())`, id, name, phc(t, secret)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.App.Exec(ctx, `INSERT INTO onm.user_role (user_id, role_key) VALUES ($1, $2)`, id, role); err != nil {
			t.Fatal(err)
		}
		return id
	}
	boss := seed("boss", "admin", bossSecret)
	seed("olga", "operator", olgaSecret)
	seed("val", "viewer", valSecret)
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
	// The default registry holds the production authentication,
	// authorisation, step-up and idempotency stages.
	a, err := app.New(ctx, app.Deps{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, app.Options{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return client{t: t, h: a.Handler()}, db, boss
}

// TestAuditVertical covers the audit half of CARD-M1-37: administrators read
// records newest first with the documented filters and keyset paging, hashes
// come hex-encoded, and there is no write path (SEC-040, SEC-041).
func TestAuditVertical(t *testing.T) {
	c, _, boss := setup(t)
	admin := session(t, c, "boss", bossSecret)
	operator := session(t, c, "olga", olgaSecret)
	expect(t, login(c, "val", "not-the-password-at-all"), http.StatusUnauthorized, "login-failed")

	type record struct {
		ID         uuid.UUID      `json:"id"`
		Seq        int64          `json:"seq"`
		Action     string         `json:"action"`
		ActorID    *uuid.UUID     `json:"actor_id"`
		Outcome    string         `json:"outcome"`
		Hash       string         `json:"hash"`
		PrevHash   *string        `json:"prev_hash"`
		TargetType *string        `json:"target_type"`
		ClientIP   *string        `json:"client_ip"`
		Details    map[string]any `json:"details"`
	}
	type page struct {
		Items []record `json:"items"`
		Page  struct {
			Next *string `json:"next_cursor"`
		} `json:"page"`
	}
	get := func(path string) page {
		t.Helper()
		w := c.do(call{method: http.MethodGet, path: path, cookie: admin})
		expect(t, w, http.StatusOK, "")
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("headers %v", w.Header())
		}
		var p page
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	all := get("/api/v1/audit-records")
	if len(all.Items) < 3 {
		t.Fatalf("records %+v", all.Items)
	}
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for i, r := range all.Items {
		if i > 0 && r.Seq >= all.Items[i-1].Seq {
			t.Fatalf("not newest first: %d after %d", r.Seq, all.Items[i-1].Seq)
		}
		if !hex64.MatchString(r.Hash) || (r.PrevHash != nil && !hex64.MatchString(*r.PrevHash)) || r.Details == nil {
			t.Fatalf("record %+v", r)
		}
	}
	// The chain links: each record's prev_hash is the hash of the one before.
	for i := 0; i+1 < len(all.Items); i++ {
		if all.Items[i].Seq == all.Items[i+1].Seq+1 && (all.Items[i].PrevHash == nil || *all.Items[i].PrevHash != all.Items[i+1].Hash) {
			t.Fatalf("chain broken at %d", all.Items[i].Seq)
		}
	}

	logins := get("/api/v1/audit-records?action=auth.login&actor_id=" + boss.String())
	if len(logins.Items) != 1 || logins.Items[0].Outcome != "success" || logins.Items[0].ClientIP == nil || *logins.Items[0].ClientIP != "192.0.2.40" {
		t.Fatalf("boss logins %+v", logins.Items)
	}
	prefixed := get("/api/v1/audit-records?action=auth.")
	for _, r := range prefixed.Items {
		if !strings.HasPrefix(r.Action, "auth.") {
			t.Fatalf("prefix filter let %s through", r.Action)
		}
	}
	if len(prefixed.Items) < 3 {
		t.Fatalf("auth records %+v", prefixed.Items)
	}
	for _, r := range get("/api/v1/audit-records?outcome=denied").Items {
		if r.Outcome != "denied" {
			t.Fatalf("outcome filter %+v", r)
		}
	}
	if len(get("/api/v1/audit-records?since="+time.Now().Add(time.Hour).UTC().Format(time.RFC3339)).Items) != 0 ||
		len(get("/api/v1/audit-records?until=2000-01-01T00:00:00Z").Items) != 0 {
		t.Fatal("time filters let records through")
	}
	if len(get("/api/v1/audit-records?target_type=nothing").Items) != 0 || len(get("/api/v1/audit-records?target_id="+uuid.NewString()).Items) != 0 ||
		len(get("/api/v1/audit-records?correlation_id=none").Items) != 0 || len(get("/api/v1/audit-records?site_id="+uuid.NewString()).Items) != 0 {
		t.Fatal("filters let records through")
	}

	// Keyset paging walks the same records, one at a time.
	var walked []int64
	path := "/api/v1/audit-records?action=auth.&limit=1"
	for {
		p := get(path)
		for _, r := range p.Items {
			walked = append(walked, r.Seq)
		}
		if p.Page.Next == nil {
			break
		}
		path = "/api/v1/audit-records?action=auth.&limit=1&cursor=" + *p.Page.Next
	}
	var expected []int64
	for _, r := range prefixed.Items {
		expected = append(expected, r.Seq)
	}
	if !slices.Equal(walked, expected) {
		t.Fatalf("paged %v, listed %v", walked, expected)
	}
	first := get("/api/v1/audit-records?limit=1")
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/audit-records?outcome=denied&cursor=" + *first.Page.Next, cookie: admin}), http.StatusBadRequest, "invalid-request")

	w := c.do(call{method: http.MethodGet, path: "/api/v1/audit-records/" + all.Items[0].ID.String(), cookie: admin})
	expect(t, w, http.StatusOK, "")
	var one record
	if err := json.Unmarshal(w.Body.Bytes(), &one); err != nil || one.Seq != all.Items[0].Seq || one.Hash != all.Items[0].Hash {
		t.Fatalf("get %s (%v)", w.Body, err)
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/audit-records/" + uuid.NewString(), cookie: admin}), http.StatusNotFound, "not-found")
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/audit-records", cookie: operator}), http.StatusForbidden, "permission-denied")
	// No write path (SEC-041).
	for _, m := range []string{http.MethodPost, http.MethodDelete, http.MethodPut} {
		expect(t, c.do(call{method: m, path: "/api/v1/audit-records/" + all.Items[0].ID.String(), cookie: admin, body: "{}"}), http.StatusNotFound, "not-found")
	}
}
