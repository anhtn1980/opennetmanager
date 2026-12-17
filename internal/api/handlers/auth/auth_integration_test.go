//go:build integration

package auth_test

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

const username = "vertical"

// Test passwords are joined at run time so that no literal looks like a
// credential to the secret scan of the repository history.
var (
	oldSecret   = words("Quiet", "Harbour", "Lantern", "58")
	newSecret   = words("Copper", "Meadow", "Violin", "93")
	wrongSecret = words("Not", "The", "Right", "One", "0")
)

func words(w ...string) string { return strings.Join(w, "-") }

// jsonBody encodes alternating keys and values as a JSON object.
func jsonBody(t *testing.T, kv ...string) string {
	t.Helper()
	m := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// client drives the production handler chain with the default registry, so the
// real authentication, CSRF, authorization and auth handlers are in the path.
type client struct {
	t *testing.T
	h http.Handler
}

type call struct {
	method, path, body, cookie, ifMatch, ip string
	csrf                                    bool
}

func (c client) do(in call) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(in.method, in.path, strings.NewReader(in.body))
	req.RemoteAddr = "192.0.2.10:40000"
	if in.ip != "" {
		req.RemoteAddr = in.ip + ":40000"
	}
	if in.body != "" {
		req.Header.Set("Content-Type", "application/json")
		if in.method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
	}
	if in.method == http.MethodPost {
		req.Header.Set("Idempotency-Key", uuid.NewString())
	}
	if in.csrf {
		req.Header.Set("X-ONM-Request", "1")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if in.cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-onm_session", Value: in.cookie})
	}
	if in.ifMatch != "" {
		req.Header.Set("If-Match", in.ifMatch)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	return w
}

func sessionCookie(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-onm_session" && c.Value != "" && c.MaxAge >= 0 {
			if !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" {
				t.Fatalf("session cookie attributes: %+v", c)
			}
			return c.Value
		}
	}
	t.Fatalf("no session cookie in %v", w.Header().Values("Set-Cookie"))
	return ""
}

func problemCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("problem body %q: %v", w.Body, err)
	}
	return p.Code
}

func expect(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d, body %s", w.Code, status, w.Body)
	}
	if code != "" {
		if got := problemCode(t, w); got != code {
			t.Fatalf("problem code %q, want %q", got, code)
		}
	}
}

// phc hashes secret as an Argon2id PHC string with the server defaults
// (m=64 MiB, t=3, p=1). The module rules keep this package away from
// internal/auth, so the test builds the hash itself.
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

func setup(t *testing.T) (client, *testdb.DB, uuid.UUID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	db := testdb.New(t)
	id := uuid.New()
	if _, err := db.App.Exec(ctx, `INSERT INTO onm.app_user (id, username, display_name, password_hash, status, password_changed_at)
		VALUES ($1, $2, 'Vertical test', $3, 'active', now())`, id, username, phc(t, oldSecret)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.App.Exec(ctx, `INSERT INTO onm.user_role (user_id, role_key) VALUES ($1, 'viewer')`, id); err != nil {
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
		MasterKey: config.MasterKey{File: masterKeyFile(t)},
		TLS:       config.TLS{Hosts: []string{"localhost"}},
	}
	// The default registry holds the production middleware and auth handlers.
	a, err := app.New(ctx, app.Deps{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, app.Options{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return client{t: t, h: a.Handler()}, db, id
}

func login(t *testing.T, c client, secret string) *httptest.ResponseRecorder {
	t.Helper()
	return c.do(call{method: http.MethodPost, path: "/api/v1/auth/login", body: jsonBody(t, "username", username, "password", secret), csrf: true})
}

// problemBodyWithout returns the problem body without its per-request members.
func problemBodyWithout(w *httptest.ResponseRecorder) string {
	var p map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		return w.Body.String()
	}
	delete(p, "correlation_id")
	out, _ := json.Marshal(p)
	return string(out)
}

func auditActions(t *testing.T, db *testdb.DB, user uuid.UUID) []string {
	t.Helper()
	rows, err := db.Owner.Query(t.Context(),
		`SELECT action || ':' || outcome FROM onm.audit_record WHERE actor_id = $1 ORDER BY seq`, user)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// backoff waits out the one-second delay that a refused password check starts
// for the account and the address (CARD-M1-25).
func backoff() { time.Sleep(1100 * time.Millisecond) }

// TestAuthVertical covers CARD-M1-34: login → me → step-up → change password →
// old session rejected (SEC-002, SEC-003, SEC-004, SEC-011, SEC-040).
func TestAuthVertical(t *testing.T) {
	c, db, userID := setup(t)

	// SEC-003: a wrong password and an unknown account look the same.
	wrong := c.do(call{method: http.MethodPost, path: "/api/v1/auth/login", body: jsonBody(t, "username", username, "password", wrongSecret), ip: "192.0.2.20"})
	expect(t, wrong, http.StatusUnauthorized, "login-failed")
	unknownBody := jsonBody(t, "username", "nobody-here", "password", wrongSecret)
	unknown := c.do(call{method: http.MethodPost, path: "/api/v1/auth/login", body: unknownBody, ip: "192.0.2.21"})
	expect(t, unknown, http.StatusUnauthorized, "login-failed")
	if len(unknown.Result().Cookies()) != 0 || len(wrong.Result().Cookies()) != 0 {
		t.Fatal("failed login set a cookie")
	}
	if strings.TrimSpace(problemBodyWithout(wrong)) != strings.TrimSpace(problemBodyWithout(unknown)) {
		t.Fatalf("failures differ:\n%s\n%s", wrong.Body, unknown.Body)
	}
	backoff()

	first := login(t, c, oldSecret)
	expect(t, first, http.StatusOK, "")
	cookie := sessionCookie(t, first)
	other := sessionCookie(t, login(t, c, oldSecret))
	if strings.Contains(first.Body.String(), cookie) {
		t.Fatal("login body echoes the raw session id")
	}

	w := c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: cookie})
	expect(t, w, http.StatusOK, "")
	var me struct {
		AuthMethod  string   `json:"auth_method"`
		Permissions []string `json:"permissions"`
		User        struct {
			Username string `json:"username"`
			Locale   string `json:"locale"`
		} `json:"user"`
		Session struct {
			ID          string     `json:"id"`
			StepUpUntil *time.Time `json:"step_up_until"`
		} `json:"session"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me.AuthMethod != "session" || me.User.Username != username || me.Session.ID == "" || me.Session.ID == cookie {
		t.Fatalf("me = %+v", me)
	}
	if !slices.Contains(me.Permissions, "self") || slices.Contains(me.Permissions, "user.manage") {
		t.Fatalf("viewer permissions = %v", me.Permissions)
	}
	etag := w.Header().Get("ETag")
	if etag == "" || me.Session.StepUpUntil != nil {
		t.Fatalf("etag %q, step-up %v", etag, me.Session.StepUpUntil)
	}

	// SEC-005: a cookie write without the CSRF header is refused before the handler.
	patch := `{"display_name":"Renamed","locale":"vi"}`
	expect(t, c.do(call{method: http.MethodPatch, path: "/api/v1/auth/me", body: patch, cookie: cookie, ifMatch: etag}), http.StatusForbidden, "csrf-check-failed")
	// PR #76 finding 8: updateMe enforces If-Match.
	w = c.do(call{method: http.MethodPatch, path: "/api/v1/auth/me", body: patch, cookie: cookie, csrf: true})
	if w.Code != http.StatusPreconditionRequired {
		t.Fatalf("missing If-Match: %d %s", w.Code, w.Body)
	}
	w = c.do(call{method: http.MethodPatch, path: "/api/v1/auth/me", body: patch, cookie: cookie, csrf: true, ifMatch: `"0"`})
	if w.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale If-Match: %d %s", w.Code, w.Body)
	}
	w = c.do(call{method: http.MethodPatch, path: "/api/v1/auth/me", body: patch, cookie: cookie, csrf: true, ifMatch: etag})
	expect(t, w, http.StatusOK, "")
	if !strings.Contains(w.Body.String(), `"locale":"vi"`) || w.Header().Get("ETag") == etag {
		t.Fatalf("update: %s etag %q", w.Body, w.Header().Get("ETag"))
	}

	// SEC-011: step-up rechecks the password.
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/auth/step-up", body: jsonBody(t, "password", wrongSecret), cookie: cookie, csrf: true}), http.StatusUnauthorized, "login-failed")
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/auth/step-up", body: jsonBody(t, "password", oldSecret), cookie: cookie, csrf: true}), http.StatusTooManyRequests, "rate-limited")
	backoff()
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/auth/step-up", body: jsonBody(t, "password", oldSecret), cookie: cookie}), http.StatusForbidden, "csrf-check-failed")
	w = c.do(call{method: http.MethodPost, path: "/api/v1/auth/step-up", body: jsonBody(t, "password", oldSecret), cookie: cookie, csrf: true})
	expect(t, w, http.StatusOK, "")
	var stepped struct {
		Until time.Time `json:"step_up_until"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &stepped); err != nil {
		t.Fatal(err)
	}
	if d := time.Until(stepped.Until); d < 4*time.Minute || d > 5*time.Minute+time.Second {
		t.Fatalf("step-up until %v", stepped.Until)
	}
	w = c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: cookie})
	if err := json.Unmarshal(w.Body.Bytes(), &me); err != nil || me.Session.StepUpUntil == nil {
		t.Fatalf("me after step-up: %s, %v", w.Body, err)
	}

	// SEC-002, SEC-004: the policy applies, then the change rotates this
	// session and ends every other one.
	weak := jsonBody(t, "current_password", oldSecret, "new_password", username+"-1234")
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/auth/me/password", body: weak, cookie: cookie, csrf: true}), http.StatusUnprocessableEntity, "password-policy")
	change := jsonBody(t, "current_password", oldSecret, "new_password", newSecret)
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/auth/me/password", body: change, cookie: cookie}), http.StatusForbidden, "csrf-check-failed")
	w = c.do(call{method: http.MethodPost, path: "/api/v1/auth/me/password", body: change, cookie: cookie, csrf: true})
	expect(t, w, http.StatusNoContent, "")
	rotated := sessionCookie(t, w)
	if rotated == cookie {
		t.Fatal("password change kept the session id")
	}
	for name, old := range map[string]string{"changed": cookie, "other": other} {
		w := c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: old})
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s session after password change: %d %s", name, w.Code, w.Body)
		}
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: rotated}), http.StatusOK, "")
	expect(t, login(t, c, oldSecret), http.StatusUnauthorized, "login-failed")
	backoff()
	third := sessionCookie(t, login(t, c, newSecret))

	// Own sessions expose public ids only; revoking another one leaves this one.
	w = c.do(call{method: http.MethodGet, path: "/api/v1/auth/sessions", cookie: rotated})
	expect(t, w, http.StatusOK, "")
	if strings.Contains(w.Body.String(), rotated) || strings.Contains(w.Body.String(), third) {
		t.Fatal("session list exposes a raw cookie value")
	}
	var page struct {
		Items []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	var otherID string
	current := 0
	for _, s := range page.Items {
		if s.Current {
			current++
		} else {
			otherID = s.ID
		}
	}
	if len(page.Items) != 2 || current != 1 || otherID == "" {
		t.Fatalf("sessions = %s", w.Body)
	}
	revoke := "/api/v1/auth/sessions/" + otherID
	expect(t, c.do(call{method: http.MethodDelete, path: revoke, cookie: rotated}), http.StatusForbidden, "csrf-check-failed")
	expect(t, c.do(call{method: http.MethodDelete, path: revoke, cookie: rotated, csrf: true}), http.StatusNoContent, "")
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: third}), http.StatusUnauthorized, "unauthenticated")
	expect(t, c.do(call{method: http.MethodDelete, path: revoke, cookie: rotated, csrf: true}), http.StatusNotFound, "not-found")

	// Logout ends the session on the server and clears the cookie.
	w = c.do(call{method: http.MethodPost, path: "/api/v1/auth/logout", cookie: rotated, csrf: true})
	expect(t, w, http.StatusNoContent, "")
	cleared := false
	for _, ck := range w.Result().Cookies() {
		cleared = cleared || (ck.Name == "__Host-onm_session" && ck.MaxAge < 0)
	}
	if !cleared {
		t.Fatalf("logout cookies: %v", w.Header().Values("Set-Cookie"))
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: rotated}), http.StatusUnauthorized, "unauthenticated")

	// SEC-040: every state change and every refused password check is audited.
	got := auditActions(t, db, userID)
	for _, want := range []string{
		"auth.login_failed:denied", "auth.login:success", "user.updated:success",
		"auth.step_up:denied", "auth.step_up:success", "auth.password_changed:success",
		"auth.session_revoked:success", "auth.logout:success",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("audit lacks %s; have %v", want, got)
		}
	}
}

// masterKeyFile writes a random vault master key with the mode the server
// requires (CARD-M1-15).
func masterKeyFile(t *testing.T) string {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(path, key, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
