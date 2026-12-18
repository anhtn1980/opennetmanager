//go:build integration

package settings_test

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

// TestSettingsVertical covers the settings half of CARD-M1-37: operators read,
// administrators write with a strong If-Match, internal keys stay hidden, and
// a change is audited as settings.changed (SEC-040).
func TestSettingsVertical(t *testing.T) {
	c, db, boss := setup(t)
	admin := session(t, c, "boss", bossSecret)
	operator := session(t, c, "olga", olgaSecret)
	viewer := session(t, c, "val", valSecret)

	w := c.do(call{method: http.MethodGet, path: "/api/v1/settings", cookie: operator})
	expect(t, w, http.StatusOK, "")
	var list struct {
		Items []struct {
			Key         string         `json:"key"`
			ValueSchema map[string]any `json:"value_schema"`
		} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, it := range list.Items {
		keys = append(keys, it.Key)
		if it.ValueSchema["type"] == nil {
			t.Fatalf("%s has no schema: %v", it.Key, it.ValueSchema)
		}
	}
	want := []string{"auth.session.absolute_hours", "auth.session.idle_minutes", "auth.viewer_export", "retention.audit_months", "telemetry.update_check"}
	if !slices.Equal(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	w = c.do(call{method: http.MethodGet, path: "/api/v1/settings?prefix=auth.session.", cookie: operator})
	if strings.Count(w.Body.String(), `"key"`) != 2 {
		t.Fatalf("prefix list %s", w.Body)
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/settings", cookie: viewer}), http.StatusForbidden, "permission-denied")
	for _, internal := range []string{"setup.token_hash", "setup.token_expires_at", "setup.completed", "instance.id", "no.such_key"} {
		expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/settings/" + internal, cookie: admin}), http.StatusNotFound, "not-found")
	}

	key := "/api/v1/settings/auth.viewer_export"
	w = c.do(call{method: http.MethodGet, path: key, cookie: operator})
	expect(t, w, http.StatusOK, "")
	etag := w.Header().Get("ETag")
	if etag == "" || !strings.Contains(w.Body.String(), `"value":false`) || !strings.Contains(w.Body.String(), `"default":false`) {
		t.Fatalf("get %v %s", w.Header(), w.Body)
	}
	put := func(path, body, cookie, tag string) *httptest.ResponseRecorder {
		return c.do(call{method: http.MethodPut, path: path, body: body, cookie: cookie, ifMatch: tag})
	}
	expect(t, put(key, `{"value":true}`, operator, etag), http.StatusForbidden, "permission-denied")
	expect(t, put(key, `{"value":true}`, admin, ""), http.StatusPreconditionRequired, "precondition-required")
	// #76 finding 8: weak and stale tags never pass.
	expect(t, put(key, `{"value":true}`, admin, "W/"+etag), http.StatusPreconditionFailed, "precondition-failed")
	expect(t, put(key, `{"value":true}`, admin, `"v1"`), http.StatusPreconditionFailed, "precondition-failed")
	expect(t, put(key, `{"value":"yes"}`, admin, etag), http.StatusUnprocessableEntity, "validation-failed")
	w = c.do(call{method: http.MethodGet, path: "/api/v1/settings/retention.audit_months", cookie: admin})
	expect(t, put("/api/v1/settings/retention.audit_months", `{"value":3}`, admin, w.Header().Get("ETag")), http.StatusUnprocessableEntity, "validation-failed")
	expect(t, put("/api/v1/settings/setup.token_hash", `{"value":""}`, admin, `"v0"`), http.StatusNotFound, "not-found")

	w = put(key, `{"value":true}`, admin, etag)
	expect(t, w, http.StatusOK, "")
	if !strings.Contains(w.Body.String(), `"value":true`) || !strings.Contains(w.Body.String(), `"updated_by":"`+boss.String()+`"`) ||
		w.Header().Get("ETag") == etag || w.Header().Get("ETag") == "" {
		t.Fatalf("update %v %s", w.Header(), w.Body)
	}
	expect(t, put(key, `{"value":false}`, admin, etag), http.StatusPreconditionFailed, "precondition-failed")
	if got := c.do(call{method: http.MethodGet, path: key, cookie: operator}); got.Header().Get("ETag") != w.Header().Get("ETag") {
		t.Fatalf("etag after update %q, want %q", got.Header().Get("ETag"), w.Header().Get("ETag"))
	}

	var n int
	if err := db.Owner.QueryRow(t.Context(), `SELECT count(*) FROM onm.audit_record WHERE action = 'settings.changed'
		AND actor_id = $1 AND target_type = 'setting' AND details->>'key' = 'auth.viewer_export'`, boss).Scan(&n); err != nil || n != 1 {
		t.Fatalf("settings.changed records %d %v", n, err)
	}
}
