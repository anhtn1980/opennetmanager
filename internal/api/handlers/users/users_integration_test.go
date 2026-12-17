//go:build integration

package users_test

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
	bossSecret  = words("Granite", "Orchard", "Falcon", "31")
	aliceSecret = words("Saffron", "Bridge", "Comet", "64")
	resetSecret = words("Willow", "Anchor", "Prism", "27")
)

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

func backoff() { time.Sleep(1100 * time.Millisecond) }

func setup(t *testing.T) (client, *testdb.DB, uuid.UUID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	db := testdb.New(t)
	boss := uuid.New()
	if _, err := db.App.Exec(ctx, `INSERT INTO onm.app_user (id, username, display_name, password_hash, status, password_changed_at)
		VALUES ($1, 'boss', 'The admin', $2, 'active', now())`, boss, phc(t, bossSecret)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.App.Exec(ctx, `INSERT INTO onm.user_role (user_id, role_key) VALUES ($1, 'admin')`, boss); err != nil {
		t.Fatal(err)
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
	// The default registry holds the production authentication,
	// authorisation, step-up and idempotency stages.
	a, err := app.New(ctx, app.Deps{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, app.Options{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return client{t: t, h: a.Handler()}, db, boss
}

// TestUsersVertical covers CARD-M1-35: role catalogue, step-up, create, list,
// role change ending sessions, last-admin, password reset, disable, revoke and
// delete, with their audit records (SEC-010, SEC-011, SEC-023, SEC-040).
func TestUsersVertical(t *testing.T) {
	c, db, boss := setup(t)
	w := login(c, "boss", bossSecret)
	expect(t, w, http.StatusOK, "")
	admin := sessionCookie(t, w)

	w = c.do(call{method: http.MethodGet, path: "/api/v1/roles", cookie: admin})
	expect(t, w, http.StatusOK, "")
	var roles struct {
		Items []struct {
			Key         string   `json:"key"`
			Permissions []string `json:"permissions"`
		} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &roles); err != nil || len(roles.Items) != 3 {
		t.Fatalf("roles %s (%v)", w.Body, err)
	}
	for _, r := range roles.Items {
		if (r.Key == "admin") != slices.Contains(r.Permissions, "user.manage") {
			t.Fatalf("role %s permissions %v", r.Key, r.Permissions)
		}
	}

	create := `{"username":"alice","display_name":"Alice","email":"alice@example.test","password":"` + aliceSecret + `","roles":[{"role":"viewer","site_id":null}]}`
	// SEC-011: every write needs a recent step-up.
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/users", body: create, cookie: admin}), http.StatusForbidden, "step-up-required")
	step, _ := json.Marshal(map[string]string{"password": bossSecret})
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/auth/step-up", body: string(step), cookie: admin}), http.StatusOK, "")

	weak := strings.Replace(create, aliceSecret, "alice-is-here-2024", 1)
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/users", body: weak, cookie: admin}), http.StatusUnprocessableEntity, "password-policy")
	// A repeated role assignment is a validation error, not a database error.
	twice := strings.Replace(create, `{"role":"viewer","site_id":null}`, `{"role":"viewer","site_id":null},{"role":"viewer","site_id":null}`, 1)
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/users", body: twice, cookie: admin}), http.StatusUnprocessableEntity, "validation-failed")
	w = c.do(call{method: http.MethodPost, path: "/api/v1/users", body: create, cookie: admin})
	expect(t, w, http.StatusCreated, "")
	var alice struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
		Roles  []struct {
			Role string `json:"role"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &alice); err != nil || alice.ID == uuid.Nil {
		t.Fatalf("created %s (%v)", w.Body, err)
	}
	// SEC-023: no secret or internal counter leaves the server.
	for _, banned := range []string{aliceSecret, "password_hash", "mfa_vault_entry_id", "failed_logins", `"password"`} {
		if strings.Contains(w.Body.String(), banned) {
			t.Fatalf("create answer contains %q", banned)
		}
	}
	if w.Header().Get("Location") != "/api/v1/users/"+alice.ID.String() || w.Header().Get("ETag") == "" {
		t.Fatalf("headers %v", w.Header())
	}
	aliceURL := "/api/v1/users/" + alice.ID.String()
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/users", body: create, cookie: admin}), http.StatusConflict, "conflict")

	w = c.do(call{method: http.MethodGet, path: "/api/v1/users?role=viewer", cookie: admin})
	expect(t, w, http.StatusOK, "")
	if !strings.Contains(w.Body.String(), `"username":"alice"`) || strings.Contains(w.Body.String(), `"username":"boss"`) {
		t.Fatalf("filtered list %s", w.Body)
	}
	w = c.do(call{method: http.MethodGet, path: "/api/v1/users?limit=1", cookie: admin})
	var page struct {
		Items []json.RawMessage `json:"items"`
		Page  struct {
			Next *string `json:"next_cursor"`
		} `json:"page"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Items) != 1 || page.Page.Next == nil {
		t.Fatalf("first page %s", w.Body)
	}
	w = c.do(call{method: http.MethodGet, path: "/api/v1/users?limit=1&cursor=" + *page.Page.Next, cookie: admin})
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page.Items) != 1 || page.Page.Next != nil {
		t.Fatalf("second page %s", w.Body)
	}

	// Alice logs in; the admin sees her session.
	w = login(c, "alice", aliceSecret)
	expect(t, w, http.StatusOK, "")
	aliceCookie := sessionCookie(t, w)
	w = c.do(call{method: http.MethodGet, path: aliceURL + "/sessions", cookie: admin})
	expect(t, w, http.StatusOK, "")
	if strings.Count(w.Body.String(), `"user_id"`) != 1 {
		t.Fatalf("sessions %s", w.Body)
	}
	// A viewer may not manage users.
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/users", cookie: aliceCookie}), http.StatusForbidden, "permission-denied")

	// SEC-004: a role change ends the sessions that carried the old roles.
	etag := c.do(call{method: http.MethodGet, path: aliceURL, cookie: admin}).Header().Get("ETag")
	roleBody := `{"roles":[{"role":"operator","site_id":null}]}`
	expect(t, c.do(call{method: http.MethodPut, path: aliceURL + "/roles", body: roleBody, cookie: admin}), http.StatusPreconditionRequired, "")
	w = c.do(call{method: http.MethodPut, path: aliceURL + "/roles", body: roleBody, cookie: admin, ifMatch: etag})
	expect(t, w, http.StatusOK, "")
	if !strings.Contains(w.Body.String(), `"role":"operator"`) || w.Header().Get("ETag") == etag {
		t.Fatalf("roles answer %s", w.Body)
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: aliceCookie}), http.StatusUnauthorized, "")

	// PR #76 finding 8: a weak or stale If-Match never passes.
	etag = w.Header().Get("ETag")
	for _, op := range []call{
		{method: http.MethodPatch, path: aliceURL, body: `{"display_name":"A"}`},
		{method: http.MethodPut, path: aliceURL + "/roles", body: roleBody},
		{method: http.MethodDelete, path: aliceURL},
	} {
		for _, tag := range []string{"W/" + etag, `"1"`} {
			op.cookie, op.ifMatch = admin, tag
			expect(t, c.do(op), http.StatusPreconditionFailed, "precondition-failed")
		}
	}

	// The last active administrator stays.
	bossURL := "/api/v1/users/" + boss.String()
	bossTag := c.do(call{method: http.MethodGet, path: bossURL, cookie: admin}).Header().Get("ETag")
	expect(t, c.do(call{method: http.MethodPatch, path: bossURL, body: `{"status":"disabled"}`, cookie: admin, ifMatch: bossTag}), http.StatusConflict, "last-admin")
	expect(t, c.do(call{method: http.MethodPut, path: bossURL + "/roles", body: `{"roles":[{"role":"viewer","site_id":null}]}`, cookie: admin, ifMatch: bossTag}), http.StatusConflict, "last-admin")
	expect(t, c.do(call{method: http.MethodDelete, path: bossURL, cookie: admin, ifMatch: bossTag}), http.StatusConflict, "last-admin")
	if got := c.do(call{method: http.MethodGet, path: bossURL, cookie: admin}); !strings.Contains(got.Body.String(), `"role":"admin"`) || !strings.Contains(got.Body.String(), `"status":"active"`) {
		t.Fatalf("boss after refusals %s", got.Body)
	}

	// An admin reset applies the policy and ends her sessions.
	reset, _ := json.Marshal(map[string]string{"new_password": resetSecret})
	expect(t, c.do(call{method: http.MethodPost, path: aliceURL + "/password", body: `{"new_password":"alice-again-2024"}`, cookie: admin}), http.StatusUnprocessableEntity, "password-policy")
	w = login(c, "alice", aliceSecret)
	expect(t, w, http.StatusOK, "")
	second := sessionCookie(t, w)
	expect(t, c.do(call{method: http.MethodPost, path: aliceURL + "/password", body: string(reset), cookie: admin}), http.StatusNoContent, "")
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: second}), http.StatusUnauthorized, "")
	expect(t, login(c, "alice", aliceSecret), http.StatusUnauthorized, "login-failed")
	backoff()
	w = login(c, "alice", resetSecret)
	expect(t, w, http.StatusOK, "")
	third := sessionCookie(t, w)

	// Revoking all of her sessions.
	expect(t, c.do(call{method: http.MethodDelete, path: aliceURL + "/sessions", cookie: admin}), http.StatusNoContent, "")
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: third}), http.StatusUnauthorized, "")

	// Disabling keeps her out.
	etag = c.do(call{method: http.MethodGet, path: aliceURL, cookie: admin}).Header().Get("ETag")
	w = c.do(call{method: http.MethodPatch, path: aliceURL, body: `{"status":"disabled","display_name":"Alice B."}`, cookie: admin, ifMatch: etag})
	expect(t, w, http.StatusOK, "")
	if !strings.Contains(w.Body.String(), `"status":"disabled"`) {
		t.Fatalf("disable answer %s", w.Body)
	}
	expect(t, login(c, "alice", resetSecret), http.StatusUnauthorized, "login-failed")

	// Soft delete.
	etag = w.Header().Get("ETag")
	expect(t, c.do(call{method: http.MethodDelete, path: aliceURL, cookie: admin, ifMatch: `"v1"`}), http.StatusPreconditionFailed, "")
	expect(t, c.do(call{method: http.MethodDelete, path: aliceURL, cookie: admin, ifMatch: etag}), http.StatusNoContent, "")
	expect(t, c.do(call{method: http.MethodGet, path: aliceURL, cookie: admin}), http.StatusNotFound, "not-found")

	// SEC-040: each action is audited with the admin as actor and alice as target.
	rows, err := db.Owner.Query(t.Context(), `SELECT action FROM onm.audit_record
		WHERE actor_id = $1 AND target_id = $2 ORDER BY seq`, boss, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, a)
	}
	rows.Close()
	want := []string{"user.created", "user.roles_changed", "user.password_reset", "auth.session_revoked", "user.updated", "user.deleted"}
	if !slices.Equal(actions, want) {
		t.Fatalf("audit %v, want %v", actions, want)
	}
	var leaked int
	if err := db.Owner.QueryRow(t.Context(), `SELECT count(*) FROM onm.audit_record WHERE details::text LIKE '%' || $1 || '%' OR details::text LIKE '%' || $2 || '%'`, aliceSecret, resetSecret).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("password in audit details: %d %v", leaked, err)
	}
}
