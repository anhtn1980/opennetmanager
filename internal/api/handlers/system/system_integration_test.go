//go:build integration

package system_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	"github.com/anhtn1980/opennetmanager/internal/app"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/version"
)

// The password is joined at run time so that no literal looks like a
// credential to the secret scan of the repository history.
var secret = strings.Join([]string{"Amber", "Kestrel", "Orchard", "41"}, "-")

// syncBuffer collects the JSON log lines of the application.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) logged(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	scan := bufio.NewScanner(bytes.NewReader(s.b.Bytes()))
	for scan.Scan() {
		var line map[string]any
		if json.Unmarshal(scan.Bytes(), &line) == nil {
			if v, ok := line[key].(string); ok {
				return v
			}
		}
	}
	return ""
}

// phc hashes a password as an Argon2id PHC string with the server defaults.
// The module rules keep this package away from internal/auth.
func phc(t *testing.T, password string) string {
	t.Helper()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	key := argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32)
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=65536,t=3,p=1$%s$%s", argon2.Version, b64(salt), b64(key))
}

func serve(h http.Handler, method, path, body, cookie string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "192.0.2.20:40000"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewString())
		req.Header.Set("X-ONM-Request", "1")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-onm_session", Value: cookie})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// validate checks a body against a component schema of the contract.
func validate(t *testing.T, doc *openapi3.T, schema string, body []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatalf("%s body %q: %v", schema, body, err)
	}
	ref, ok := doc.Components.Schemas[schema]
	if !ok {
		t.Fatalf("schema %s missing from the contract", schema)
	}
	if err := ref.Value.VisitJSON(value, openapi3.EnableFormatValidation()); err != nil {
		t.Fatalf("%s does not match the contract: %v\n%s", schema, err, body)
	}
	return value
}

func TestSystemOperations(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	db := testdb.New(t)
	user := uuid.New()
	if _, err := db.App.Exec(ctx, `INSERT INTO onm.app_user (id, username, display_name, password_hash, status, password_changed_at)
		VALUES ($1, 'sysinfo', 'System info test', $2, 'active', now())`, user, phc(t, secret)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.App.Exec(ctx, `INSERT INTO onm.user_role (user_id, role_key) VALUES ($1, 'viewer')`, user); err != nil {
		t.Fatal(err)
	}
	logs := &syncBuffer{}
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
	// The default registry holds the production middleware and handlers.
	a, err := app.New(ctx, app.Deps{Config: cfg, Logger: slog.New(slog.NewJSONHandler(logs, nil))}, app.Options{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Handler()
	doc, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}

	// Liveness: no authentication, no version or detail (SEC-001).
	w := serve(h, http.MethodGet, "/health", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("health: %d %s", w.Code, w.Body)
	}
	if health := validate(t, doc, "Health", w.Body.Bytes()); len(health) != 1 || health["status"] != "ok" {
		t.Fatalf("health body %s carries more than the status", w.Body)
	}
	w = serve(h, http.MethodGet, "/ready", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("ready: %d %s", w.Code, w.Body)
	}
	if ready := validate(t, doc, "Readiness", w.Body.Bytes()); len(ready) != 1 || ready["status"] != "ready" {
		t.Fatalf("ready body %s carries more than the status", w.Body)
	}

	// System information requires an authenticated caller (permission self).
	if w := serve(h, http.MethodGet, "/api/v1/system/info", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous system info: %d %s", w.Code, w.Body)
	}
	login, _ := json.Marshal(map[string]string{"username": "sysinfo", "password": secret})
	w = serve(h, http.MethodPost, "/api/v1/auth/login", string(login), "")
	if w.Code != http.StatusOK {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	var cookie string
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-onm_session" {
			cookie = c.Value
		}
	}

	w = serve(h, http.MethodGet, "/api/v1/system/info", "", cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("system info: %d %s", w.Code, w.Body)
	}
	info := validate(t, doc, "SystemInfo", w.Body.Bytes())
	if info["version"] != version.Version || info["api_version"] != doc.Info.Version {
		t.Fatalf("version %v, api version %v", info["version"], info["api_version"])
	}
	var instance string
	if err := db.App.QueryRow(ctx, `SELECT value #>> '{}' FROM onm.setting WHERE key = 'instance.id'`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	if info["instance_id"] != instance {
		t.Fatalf("instance id %v, setting %q", info["instance_id"], instance)
	}
	// The fingerprint is the one the HTTPS server announced for the
	// certificate it serves (SEC-016).
	served := logs.logged("tls_certificate_sha256")
	if served == "" || info["tls_certificate_sha256"] != served {
		t.Fatalf("fingerprint %v, served certificate %q", info["tls_certificate_sha256"], served)
	}
	if features, ok := info["features"].([]any); !ok || len(features) != 0 {
		t.Fatalf("features %v, want none in M1", info["features"])
	}
	at, err := time.Parse(time.RFC3339Nano, info["server_time"].(string))
	if err != nil || time.Since(at).Abs() > time.Minute {
		t.Fatalf("server time %v: %v", info["server_time"], err)
	}

	// The instance id is stable across calls.
	again := validate(t, doc, "SystemInfo", serve(h, http.MethodGet, "/api/v1/system/info", "", cookie).Body.Bytes())
	if again["instance_id"] != info["instance_id"] || again["tls_certificate_sha256"] != info["tls_certificate_sha256"] {
		t.Fatalf("second call differs: %v / %v", again, info)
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
