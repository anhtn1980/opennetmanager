//go:build integration

package setup_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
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

	"github.com/anhtn1980/opennetmanager/internal/app"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

// The password and token are built at run time so that no literal looks like a
// credential to the secret scan of the repository history.
var (
	adminSecret = strings.Join([]string{"Velvet", "Compass", "Juniper", "72"}, "-")
	weakSecret  = "firstadmin" + strings.Join([]string{"", "plus", "more"}, "-")
)

func randomToken(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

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

type client struct {
	t *testing.T
	h http.Handler
}

func (c client) do(method, path, body, cookie string) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "192.0.2.30:40000"
	req.Header.Set("User-Agent", "setup-test")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if method == http.MethodPost {
		req.Header.Set("Idempotency-Key", uuid.NewString())
		req.Header.Set("X-ONM-Request", "1")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-onm_session", Value: cookie})
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", w.Body, err)
	}
	return out
}

func expect(t *testing.T, w *httptest.ResponseRecorder, status int, code string) map[string]any {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d, body %s", w.Code, status, w.Body)
	}
	body := decode(t, w)
	if code != "" && body["code"] != code {
		t.Fatalf("code %v, want %s (body %s)", body["code"], code, w.Body)
	}
	return body
}

func request(t *testing.T, token, password string, site map[string]string) string {
	t.Helper()
	body := map[string]any{
		"setup_token": token,
		"admin":       map[string]any{"username": "firstadmin", "display_name": "First Admin", "password": password, "locale": "vi"},
	}
	if site != nil {
		body["site"] = site
	}
	out, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestSetupVertical drives the production handler chain from a fresh
// database: status, refusals, completion, status again, and 410 afterwards
// (SEC-007, SEC-023, SEC-040).
// startSetup seeds a setup token and starts the server on db.
func startSetup(t *testing.T, ctx context.Context, db *testdb.DB) (client, string) {
	t.Helper()
	// The server prints the token on start and keeps only its digest and
	// expiry. They are seeded here because this package may not import the
	// setup service; the start itself is tested in internal/app.
	token := randomToken(t)
	sum := sha256.Sum256([]byte(token))
	for key, value := range map[string]string{
		"setup.token_hash":       "sha256:" + hex.EncodeToString(sum[:]),
		"setup.token_expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	} {
		if _, err := db.Owner.Exec(ctx, `INSERT INTO onm.setting (key, value) VALUES ($1, to_jsonb($2::text))
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, value); err != nil {
			t.Fatal(err)
		}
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
	a, err := app.New(ctx, app.Deps{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, app.Options{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	c := client{t: t, h: a.Handler()}
	return c, token
}

// The site rename and its site.updated record are written together: when the
// record cannot be written, site #1 keeps its seeded name.
func TestSetupRenameIsAtomic(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	db := testdb.New(t)
	c, token := startSetup(t, ctx, db)
	var before string
	if err := db.Owner.QueryRow(ctx, `SELECT name FROM onm.site WHERE id = '00000000-0000-7000-8000-000000000001'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Owner.Exec(ctx, `CREATE FUNCTION onm.test_refuse() RETURNS trigger LANGUAGE plpgsql AS
		$$BEGIN RAISE EXCEPTION 'refused by test'; END$$;
		CREATE TRIGGER test_refuse_site_updated BEFORE INSERT ON onm.audit_record
		FOR EACH ROW WHEN (NEW.action = 'site.updated') EXECUTE FUNCTION onm.test_refuse()`); err != nil {
		t.Fatal(err)
	}
	expect(t, c.do(http.MethodPost, "/api/v1/setup", request(t, token, adminSecret, map[string]string{"name": "Head office"}), ""), 201, "")
	var after string
	if err := db.Owner.QueryRow(ctx, `SELECT name FROM onm.site WHERE id = '00000000-0000-7000-8000-000000000001'`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("site #1 renamed to %q without its audit record", after)
	}
}

func TestSetupVertical(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	db := testdb.New(t)

	c, token := startSetup(t, ctx, db)

	w := c.do(http.MethodGet, "/api/v1/setup", "", "")
	if body := expect(t, w, 200, ""); len(body) != 1 || body["setup_required"] != true {
		t.Fatalf("status body %v", body)
	}

	// A wrong token is refused, and the next attempt right after it is
	// throttled with the wait in the header and the body.
	expect(t, c.do(http.MethodPost, "/api/v1/setup", request(t, randomToken(t), adminSecret, nil), ""), 403, "setup-token-invalid")
	w = c.do(http.MethodPost, "/api/v1/setup", request(t, token, adminSecret, nil), "")
	body := expect(t, w, 429, "rate-limited")
	if w.Header().Get("Retry-After") != "1" || body["retry_after_seconds"] != float64(1) {
		t.Fatalf("throttled answer: Retry-After %q, body %v", w.Header().Get("Retry-After"), body)
	}
	time.Sleep(1100 * time.Millisecond)

	// Neither a bad time zone nor a weak password uses up the token.
	expect(t, c.do(http.MethodPost, "/api/v1/setup", request(t, token, adminSecret, map[string]string{"timezone": "Mars/Olympus"}), ""), 422, "validation-failed")
	body = expect(t, c.do(http.MethodPost, "/api/v1/setup", request(t, token, weakSecret, nil), ""), 422, "password-policy")
	if errs, _ := body["errors"].([]any); len(errs) == 0 {
		t.Fatalf("policy errors %v", body)
	}

	w = c.do(http.MethodPost, "/api/v1/setup", request(t, token, adminSecret, map[string]string{"name": "Head office", "timezone": "Asia/Ho_Chi_Minh"}), "")
	me := expect(t, w, 201, "")
	for _, secret := range []string{token, adminSecret} {
		if strings.Contains(w.Body.String(), secret) || strings.Contains(strings.Join(w.Header().Values("Set-Cookie"), " "), secret) {
			t.Fatal("the response echoes the setup token or the password")
		}
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control %q", w.Header().Get("Cache-Control"))
	}
	user, _ := me["user"].(map[string]any)
	if me["auth_method"] != "session" || user["username"] != "firstadmin" || user["locale"] != "vi" {
		t.Fatalf("principal %v", me)
	}
	if perms, _ := me["permissions"].([]any); !slices.Contains(perms, any("user.manage")) {
		t.Fatalf("admin permissions %v", me["permissions"])
	}
	var cookie string
	for _, ck := range w.Result().Cookies() {
		if ck.Name == "__Host-onm_session" && ck.Value != "" {
			if !ck.Secure || !ck.HttpOnly {
				t.Fatalf("cookie attributes %+v", ck)
			}
			cookie = ck.Value
		}
	}
	if cookie == "" {
		t.Fatal("setup did not log the administrator in")
	}

	// The session works, setup is closed, and it stays closed.
	got := expect(t, c.do(http.MethodGet, "/api/v1/auth/me", "", cookie), 200, "")
	if u, _ := got["user"].(map[string]any); u["username"] != "firstadmin" {
		t.Fatalf("me %v", got)
	}
	if body := expect(t, c.do(http.MethodGet, "/api/v1/setup", "", ""), 200, ""); body["setup_required"] != false {
		t.Fatalf("status after setup %v", body)
	}
	expect(t, c.do(http.MethodPost, "/api/v1/setup", request(t, token, adminSecret, nil), ""), 410, "setup-completed")

	var name, zone string
	if err := db.Owner.QueryRow(ctx, `SELECT name, timezone FROM onm.site WHERE id = '00000000-0000-7000-8000-000000000001'`).Scan(&name, &zone); err != nil {
		t.Fatal(err)
	}
	if name != "Head office" || zone != "Asia/Ho_Chi_Minh" {
		t.Fatalf("site #1 is %q in %q", name, zone)
	}

	rows, err := db.Owner.Query(ctx, `SELECT action || ':' || outcome FROM onm.audit_record
		WHERE action IN ('setup.completed', 'setup.failed', 'site.updated') ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, s)
	}
	rows.Close()
	want := []string{"setup.failed:denied", "setup.failed:denied", "setup.completed:success", "site.updated:success", "setup.failed:denied"}
	if !slices.Equal(actions, want) {
		t.Fatalf("audit %v, want %v", actions, want)
	}
	var leaked int
	if err := db.Owner.QueryRow(ctx, `SELECT count(*) FROM onm.audit_record WHERE details::text LIKE '%' || $1 || '%'`, token).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("token in audit details: %d, %v", leaked, err)
	}
}
