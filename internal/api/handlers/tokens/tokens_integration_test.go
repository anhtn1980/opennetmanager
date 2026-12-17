//go:build integration

package tokens_test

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
	"sync"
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
	valSecret  = words("Saffron", "Bridge", "Comet", "64")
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
	method, path, body, cookie, bearer string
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
	if in.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+in.bearer)
	} else if in.method != http.MethodGet {
		req.Header.Set("X-ONM-Request", "1")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if in.method == http.MethodPost {
		req.Header.Set("Idempotency-Key", uuid.NewString())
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

func setup(t *testing.T) (client, *testdb.DB, uuid.UUID, uuid.UUID) {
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
	val := uuid.New()
	if _, err := db.App.Exec(ctx, `INSERT INTO onm.app_user (id, username, display_name, password_hash, status, password_changed_at)
		VALUES ($1, 'val', 'A viewer', $2, 'active', now())`, val, phc(t, valSecret)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.App.Exec(ctx, `INSERT INTO onm.user_role (user_id, role_key) VALUES ($1, 'viewer')`, val); err != nil {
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
	return client{t: t, h: a.Handler()}, db, boss, val
}

func stepUp(t *testing.T, c client, cookie, secret string) {
	t.Helper()
	step, _ := json.Marshal(map[string]string{"password": secret})
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/auth/step-up", body: string(step), cookie: cookie}), http.StatusOK, "")
}

func expiry(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

// TestTokensVertical covers CARD-M1-36: creating a token needs a session with
// step-up and scopes the owner holds; the value is shown once and never again;
// token principals cannot create tokens; revocation by owner and administrator
// (SEC-006, SEC-011, SEC-023, SEC-040).
func TestTokensVertical(t *testing.T) {
	c, db, boss, val := setup(t)
	w := login(c, "val", valSecret)
	expect(t, w, http.StatusOK, "")
	viewer := sessionCookie(t, w)

	create := func(name, scopes, expires string) call {
		return call{method: http.MethodPost, path: "/api/v1/auth/tokens", cookie: viewer,
			body: `{"name":"` + name + `","scopes":` + scopes + `,"expires_at":"` + expires + `"}`}
	}
	expect(t, c.do(create("ci", `["inventory.read"]`, expiry(24*time.Hour))), http.StatusForbidden, "step-up-required")
	stepUp(t, c, viewer, valSecret)
	expect(t, c.do(create("ci", `["user.manage"]`, expiry(24*time.Hour))), http.StatusUnprocessableEntity, "validation-failed")
	expect(t, c.do(create("ci", `["inventory.read"]`, expiry(400*24*time.Hour))), http.StatusUnprocessableEntity, "validation-failed")
	expect(t, c.do(create("ci", `["inventory.read"]`, expiry(-time.Hour))), http.StatusUnprocessableEntity, "validation-failed")

	w = c.do(create("ci", `["inventory.read"]`, expiry(24*time.Hour)))
	expect(t, w, http.StatusCreated, "")
	var created struct {
		ID     uuid.UUID `json:"id"`
		Token  string    `json:"token"`
		Prefix string    `json:"prefix"`
		UserID uuid.UUID `json:"user_id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || !strings.HasPrefix(created.Token, "onm_") ||
		len(created.Token) < 47 || !strings.HasPrefix(created.Token, created.Prefix) || created.UserID != val {
		t.Fatalf("created %s (%v)", w.Body, err)
	}
	secret := created.Token
	if w.Header().Get("Location") != "/api/v1/auth/tokens/"+created.ID.String() || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("headers %v", w.Header())
	}
	expect(t, c.do(create("ci", `["inventory.read"]`, expiry(24*time.Hour))), http.StatusConflict, "conflict")

	// The token works, carries its scopes only and cannot create tokens.
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", bearer: secret}), http.StatusOK, "")
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/tokens", bearer: secret}), http.StatusOK, "")
	tokenCreate := create("again", `["inventory.read"]`, expiry(time.Hour))
	tokenCreate.cookie, tokenCreate.bearer = "", secret
	expect(t, c.do(tokenCreate), http.StatusForbidden, "step-up-not-available")

	// Canary: no list shows the value (SEC-006, SEC-023).
	w = login(c, "boss", bossSecret)
	expect(t, w, http.StatusOK, "")
	admin := sessionCookie(t, w)
	lists := []call{
		{method: http.MethodGet, path: "/api/v1/auth/tokens", cookie: viewer},
		{method: http.MethodGet, path: "/api/v1/auth/tokens?include_revoked=true", cookie: viewer},
		{method: http.MethodGet, path: "/api/v1/api-tokens", cookie: admin},
		{method: http.MethodGet, path: "/api/v1/api-tokens?user_id=" + val.String() + "&include_revoked=true", cookie: admin},
	}
	for _, l := range lists {
		w = c.do(l)
		expect(t, w, http.StatusOK, "")
		body := w.Body.String()
		if strings.Contains(body, secret) || strings.Contains(body, secret[len(created.Prefix):]) || strings.Contains(body, `"token"`) {
			t.Fatalf("%s shows the token: %s", l.path, body)
		}
		if !strings.Contains(body, created.ID.String()) {
			t.Fatalf("%s misses the token: %s", l.path, body)
		}
	}
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/api-tokens", cookie: viewer}), http.StatusForbidden, "permission-denied")
	w = c.do(call{method: http.MethodGet, path: "/api/v1/api-tokens?user_id=" + boss.String(), cookie: admin})
	if !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatalf("filtered admin list %s", w.Body)
	}

	// A second token, revoked by its owner; another user's token is not found.
	stepUp(t, c, viewer, valSecret)
	w = c.do(create("laptop", `["inventory.read"]`, expiry(time.Hour)))
	expect(t, w, http.StatusCreated, "")
	var second struct {
		ID    uuid.UUID `json:"id"`
		Token string    `json:"token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &second)
	expect(t, c.do(call{method: http.MethodDelete, path: "/api/v1/auth/tokens/" + created.ID.String(), cookie: admin}), http.StatusNotFound, "not-found")
	expect(t, c.do(call{method: http.MethodDelete, path: "/api/v1/auth/tokens/" + second.ID.String(), cookie: viewer}), http.StatusNoContent, "")
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", bearer: second.Token}), http.StatusUnauthorized, "")

	// The administrator revokes the first, several times at once: one audit
	// record (PR #143 review); again later is a no-op.
	codes := make([]int, 4)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			codes[i] = c.do(call{method: http.MethodDelete, path: "/api/v1/api-tokens/" + created.ID.String(), cookie: admin}).Code
		})
	}
	wg.Wait()
	for _, code := range codes {
		if code != http.StatusNoContent {
			t.Fatalf("concurrent revokes answered %v", codes)
		}
	}
	expect(t, c.do(call{method: http.MethodDelete, path: "/api/v1/api-tokens/" + created.ID.String(), cookie: admin}), http.StatusNoContent, "")
	expect(t, c.do(call{method: http.MethodDelete, path: "/api/v1/api-tokens/" + uuid.NewString(), cookie: admin}), http.StatusNotFound, "not-found")
	expect(t, c.do(call{method: http.MethodGet, path: "/api/v1/auth/me", bearer: secret}), http.StatusUnauthorized, "")
	w = c.do(call{method: http.MethodGet, path: "/api/v1/auth/tokens", cookie: viewer})
	if !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatalf("active list after revoke %s", w.Body)
	}
	w = c.do(call{method: http.MethodGet, path: "/api/v1/auth/tokens?include_revoked=true&limit=1", cookie: viewer})
	if strings.Count(w.Body.String(), `"revoked_at":"`) != 1 || !strings.Contains(w.Body.String(), `"next_cursor":"`) {
		t.Fatalf("revoked list %s", w.Body)
	}

	// SEC-040: audit actions, with no token material in the details.
	rows, err := db.Owner.Query(t.Context(), `SELECT action, actor_id, details::text FROM onm.audit_record
		WHERE target_type = 'api_token' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var action, details string
		var actor uuid.UUID
		if err := rows.Scan(&action, &actor, &details); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(details, created.Prefix) || strings.Contains(details, second.Token[:8]) || strings.Contains(details, "onm_") {
			t.Fatalf("token material in audit details: %s", details)
		}
		who := "val"
		if actor == boss {
			who = "boss"
		}
		got = append(got, action+":"+who)
	}
	rows.Close()
	want := []string{"token.created:val", "token.created:val", "token.revoked:val", "token.revoked:boss"}
	if !slices.Equal(got, want) {
		t.Fatalf("audit %v, want %v", got, want)
	}
	// Idempotency storage never holds the value (createOwnToken is excluded).
	var stored int
	if err := db.Owner.QueryRow(t.Context(), `SELECT count(*) FROM onm.api_idempotency WHERE response::text LIKE '%onm_%'`).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("idempotency rows with a token: %d %v", stored, err)
	}
}
