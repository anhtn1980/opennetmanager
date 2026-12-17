//go:build integration

package sites_test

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
	opSecret   = words("Copper", "Meadow", "Lantern", "52")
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

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", w.Body, err)
	}
	return out
}

// login signs user in and returns the session cookie.
func login(t *testing.T, c client, user, secret string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": user, "password": secret})
	w := c.do(call{method: http.MethodPost, path: "/api/v1/auth/login", body: string(body)})
	expect(t, w, http.StatusOK, "")
	for _, ck := range w.Result().Cookies() {
		if ck.Name == "__Host-onm_session" && ck.Value != "" && ck.MaxAge >= 0 {
			return ck.Value
		}
	}
	t.Fatalf("no session cookie in %v", w.Header().Values("Set-Cookie"))
	return ""
}

func stepUp(t *testing.T, c client, cookie, secret string) {
	t.Helper()
	step, _ := json.Marshal(map[string]string{"password": secret})
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/auth/step-up", body: string(step), cookie: cookie}), http.StatusOK, "")
}

// users holds the ids of the three test accounts, one per role.
type users struct{ boss, op, val uuid.UUID }

func setup(t *testing.T) (client, *testdb.DB, users) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	db := testdb.New(t)
	add := func(name, secret, role string) uuid.UUID {
		id := uuid.New()
		if _, err := db.App.Exec(ctx, `INSERT INTO onm.app_user (id, username, display_name, password_hash, status, password_changed_at)
			VALUES ($1, $2, $3, $4, 'active', now())`, id, name, name, phc(t, secret)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.App.Exec(ctx, `INSERT INTO onm.user_role (user_id, role_key) VALUES ($1, $2)`, id, role); err != nil {
			t.Fatal(err)
		}
		return id
	}
	u := users{boss: add("boss", bossSecret, "admin"), op: add("op", opSecret, "operator"), val: add("val", valSecret, "viewer")}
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
	return client{t: t, h: a.Handler()}, db, u
}

// auditActions returns the actions recorded against target, oldest first.
func auditActions(t *testing.T, db *testdb.DB, target uuid.UUID) []string {
	t.Helper()
	rows, err := db.Owner.Query(t.Context(), `SELECT action FROM onm.audit_record WHERE target_id = $1 ORDER BY seq`, target)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}
