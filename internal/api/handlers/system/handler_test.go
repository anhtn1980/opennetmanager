package system

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/system"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
)

// fingerprintPattern is the pattern of SystemInfo.tls_certificate_sha256.
var fingerprintPattern = regexp.MustCompile(`^[0-9A-F]{2}(:[0-9A-F]{2}){31}$`)

func testHandler(t *testing.T, info func(*http.Request) (api.SystemInfo, error)) Handler {
	t.Helper()
	problems, err := httpx.NewProblems(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return Handler{Info: info, Problems: problems}
}

func TestGetSystemInfoWritesJSON(t *testing.T) {
	fp := "AB"
	h := testHandler(t, func(*http.Request) (api.SystemInfo, error) {
		return api.SystemInfo{Version: "1.2.3", ApiVersion: "0.1.0", TlsCertificateSha256: &fp}, nil
	})
	w := httptest.NewRecorder()
	h.GetSystemInfo(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/info", nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, content type %q", w.Code, w.Header().Get("Content-Type"))
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	// A nil feature list is written as an empty array: the member is required.
	if features, ok := body["features"].([]any); !ok || len(features) != 0 {
		t.Fatalf("features = %#v, want []", body["features"])
	}
	if body["version"] != "1.2.3" || body["api_version"] != "0.1.0" || body["tls_certificate_sha256"] != "AB" {
		t.Fatalf("body = %s", w.Body)
	}
}

func TestGetSystemInfoFailureIsInternalError(t *testing.T) {
	h := testHandler(t, func(*http.Request) (api.SystemInfo, error) {
		return api.SystemInfo{}, errors.New("settings table unreachable at db.internal:5432")
	})
	w := httptest.NewRecorder()
	h.GetSystemInfo(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/info", nil))
	var p struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusInternalServerError || p.Code != string(httpx.CodeInternalError) {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "db.internal") {
		t.Fatalf("internal detail leaked: %s", w.Body)
	}
}

type recordingMux struct{ patterns []string }

func (m *recordingMux) HandleFunc(pattern string, _ func(http.ResponseWriter, *http.Request)) {
	m.patterns = append(m.patterns, pattern)
}

func TestMountRegistersOnlySystemInfo(t *testing.T) {
	var mux recordingMux
	Mount(&mux, testHandler(t, nil))
	if len(mux.patterns) != 1 || mux.patterns[0] != InfoPattern {
		t.Fatalf("patterns = %v, want only %q (liveness and readiness are reserved)", mux.patterns, InfoPattern)
	}
}

func selfSigned(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestCertificateFingerprint(t *testing.T) {
	leaf, issuer := selfSigned(t), selfSigned(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "chain.pem")
	// A non-certificate block before the chain is skipped; the first
	// certificate is the leaf the server presents.
	data := pem.EncodeToMemory(&pem.Block{Type: "EC PARAMETERS", Bytes: []byte{6, 8, 42}})
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf})...)
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: issuer})...)
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := CertificateFingerprint(file)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(leaf)
	if !fingerprintPattern.MatchString(got) || strings.ReplaceAll(got, ":", "") != strings.ToUpper(hex.EncodeToString(sum[:])) {
		t.Fatalf("fingerprint %q does not match the leaf", got)
	}

	missing := filepath.Join(dir, "no-such-secret-path.pem")
	if _, err := CertificateFingerprint(missing); err == nil || strings.Contains(err.Error(), "no-such-secret-path") {
		t.Fatalf("missing file: err = %v (must fail without naming the file)", err)
	}
	empty := filepath.Join(dir, "empty.pem")
	if err := os.WriteFile(empty, []byte("not pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := CertificateFingerprint(empty); err == nil {
		t.Fatal("a file without a certificate must fail")
	}
}
