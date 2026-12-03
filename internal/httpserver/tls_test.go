package httpserver

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"errors"
	"io/fs"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

// fingerprintRE is the pattern of SystemInfo.tls_certificate_sha256.
var fingerprintRE = regexp.MustCompile(`^[0-9A-F]{2}(:[0-9A-F]{2}){31}$`)

var hosts = config.TLS{Hosts: []string{"onm.example.net", "192.0.2.10", "2001:db8::10"}}

func load(t *testing.T, c config.TLS, dir string, now time.Time) (certificate, string) {
	t.Helper()
	logs := &syncBuffer{}
	cert, err := loadCertificate(c, dir, logging.New(logs, logging.Options{}), now)
	if err != nil {
		t.Fatal(err)
	}
	return cert, logs.String()
}

func TestGeneratedCertificate(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	cert, _ := load(t, hosts, dir, now)
	leaf := cert.tls.Leaf
	key, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		t.Errorf("key %T", leaf.PublicKey)
	}
	for _, h := range hosts.Hosts {
		if err := leaf.VerifyHostname(h); err != nil {
			t.Error(err)
		}
	}
	if len(leaf.DNSNames) != 1 || len(leaf.IPAddresses) != 2 || leaf.IsCA {
		t.Errorf("SAN %v %v, CA %v", leaf.DNSNames, leaf.IPAddresses, leaf.IsCA)
	}
	if !cert.generated || cert.operator || !fingerprintRE.MatchString(cert.fingerprint) {
		t.Errorf("%v %v %q", cert.generated, cert.operator, cert.fingerprint)
	}
	if got := leaf.NotAfter.Sub(leaf.NotBefore); got > 825*24*time.Hour || !leaf.NotBefore.Before(now) {
		t.Errorf("valid for %v from %v", got, leaf.NotBefore)
	}

	again, logs := load(t, hosts, dir, now)
	if again.generated || again.fingerprint != cert.fingerprint || logs != "" {
		t.Errorf("not reused: %v %s", again.generated, logs)
	}
	_, logs = load(t, config.TLS{Hosts: []string{"other.example.net"}}, dir, now)
	if !strings.Contains(logs, "does not cover") {
		t.Errorf("no host warning: %s", logs)
	}
	renewed, logs := load(t, hosts, dir, now.Add(certValidity+time.Hour))
	if !renewed.generated || renewed.fingerprint == cert.fingerprint || !strings.Contains(logs, "expired") {
		t.Errorf("not renewed: %v %s", renewed.generated, logs)
	}
	entries, err := os.ReadDir(filepath.Join(dir, tlsDir))
	if err != nil || len(entries) != 2 {
		t.Errorf("files: %v %v", entries, err)
	}
}

func TestKeyFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX file modes")
	}
	dir := t.TempDir()
	load(t, hosts, dir, time.Now())
	key := filepath.Join(dir, tlsDir, keyName)
	check := func(name string, want fs.FileMode) {
		t.Helper()
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %o, want %o", name, got, want)
		}
	}
	check(key, 0o600)
	check(filepath.Dir(key), 0o700)
	if err := os.Chmod(key, 0o644); err != nil {
		t.Fatal(err)
	}
	load(t, hosts, dir, time.Now())
	check(key, 0o600)
}

func TestBrokenGeneratedPair(t *testing.T) {
	log := logging.New(&syncBuffer{}, logging.Options{})
	dir := t.TempDir()
	first, _ := load(t, hosts, dir, time.Now())
	certFile, keyFile := filepath.Join(dir, tlsDir, certName), filepath.Join(dir, tlsDir, keyName)

	// A key without a certificate is an interrupted first start.
	if err := os.Remove(certFile); err != nil {
		t.Fatal(err)
	}
	if next, _ := load(t, hosts, dir, time.Now()); !next.generated || next.fingerprint == first.fingerprint {
		t.Error("not regenerated")
	}
	// A certificate without its key is not silently replaced.
	if err := os.Remove(keyFile); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCertificate(hosts, dir, log, time.Now()); err == nil || !strings.Contains(err.Error(), "delete") {
		t.Errorf("missing key: %v", err)
	}
	if err := os.WriteFile(keyFile, []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCertificate(hosts, dir, log, time.Now()); err == nil {
		t.Error("bad key accepted")
	}
}

// A renewal interrupted between the two files must not leave a pair that stops
// every later start.
func TestInterruptedRenewal(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	load(t, hosts, dir, now)
	later := now.Add(certValidity)
	writePEM = func(name string, data []byte, mode os.FileMode) error {
		if filepath.Base(name) == certName {
			return errors.New("disk full")
		}
		return writeFile(name, data, mode)
	}
	t.Cleanup(func() { writePEM = writeFile })
	if _, err := loadCertificate(hosts, dir, logging.New(&syncBuffer{}, logging.Options{}), later); err == nil {
		t.Fatal("write failure not reported")
	}
	writePEM = writeFile
	if cert, _ := load(t, hosts, dir, later); !cert.generated {
		t.Error("not regenerated")
	}
}

func TestOperatorCertificateAndHSTS(t *testing.T) {
	src := t.TempDir()
	made, _ := load(t, hosts, src, time.Now())
	logs := &syncBuffer{}
	o := testOptions(t, logs)
	o.TLS = config.TLS{CertFile: filepath.Join(src, tlsDir, certName), KeyFile: filepath.Join(src, tlsDir, keyName)}
	s := newServer(t, o)
	if s.CertificateFingerprint() != made.fingerprint {
		t.Errorf("fingerprint %s, want %s", s.CertificateFingerprint(), made.fingerprint)
	}
	if _, err := os.Stat(filepath.Join(o.DataDir, tlsDir)); err == nil {
		t.Error("generated a certificate although an operator one is configured")
	}
	for _, p := range []string{"/", "/health", "/assets/none"} {
		if got := serve(s, httptest.NewRequest("GET", p, nil)).Header().Get("Strict-Transport-Security"); got != hsts {
			t.Errorf("%s: HSTS %q", p, got)
		}
	}

	for _, bad := range []config.TLS{
		{CertFile: "pasted-s3cr3t", KeyFile: o.TLS.KeyFile},
		{CertFile: o.TLS.CertFile, KeyFile: "pasted-s3cr3t"},
		{CertFile: o.TLS.CertFile, KeyFile: o.TLS.CertFile},
	} {
		o.TLS = bad
		if _, err := New(o); err == nil || strings.Contains(err.Error(), "s3cr3t") || strings.Contains(err.Error(), src) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

func TestFingerprintIsLogged(t *testing.T) {
	logs := &syncBuffer{}
	s := newServer(t, testOptions(t, logs))
	if !fingerprintRE.MatchString(s.CertificateFingerprint()) {
		t.Fatalf("format %q", s.CertificateFingerprint())
	}
	if want := `"tls_certificate_sha256":"` + s.CertificateFingerprint() + `"`; !strings.Contains(logs.String(), want) {
		t.Errorf("log lacks %s: %s", want, logs)
	}
}

// The fingerprint reaches the console at the strictest log level too, on first
// start, on later starts and after a renewal.
func TestFingerprintIsLoggedAtErrorLevel(t *testing.T) {
	logs := &syncBuffer{}
	o := testOptions(t, logs)
	o.Logger = logging.New(logs, logging.Options{Level: slog.LevelError, Component: "httpserver"})
	check := func(when string, s *Server) {
		t.Helper()
		out := logs.String()
		for _, want := range []string{`"tls_certificate_sha256":"` + s.CertificateFingerprint() + `"`, `"component":"httpserver"`} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: log lacks %s: %s", when, want, out)
			}
		}
	}
	first := newServer(t, o)
	check("first start", first)
	logs.Reset()
	check("later start", newServer(t, o))

	o.DataDir = t.TempDir()
	expired, _ := load(t, hosts, o.DataDir, time.Now().Add(-certValidity))
	logs.Reset()
	renewed := newServer(t, o)
	if renewed.CertificateFingerprint() == expired.fingerprint {
		t.Fatal("not renewed")
	}
	check("after renewal", renewed)
}

func TestFingerprintFormat(t *testing.T) {
	// SHA-256 of "abc" (FIPS 180-2 test vector).
	want := "BA:78:16:BF:8F:01:CF:EA:41:41:40:DE:5D:AE:22:23:B0:03:61:A3:96:17:7A:9C:B4:10:FF:61:F2:00:15:AD"
	if got := fingerprint([]byte("abc")); got != want {
		t.Errorf("got %s", got)
	}
}
