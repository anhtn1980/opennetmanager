package httpserver

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

// syncBuffer is a log sink safe for the server goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.b.Reset()
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

var testProblem = ProblemWriterFunc(func(w http.ResponseWriter, _ *http.Request, status int, code string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"type":"urn:onm:problem:`+code+`"}`)
})

var testUI = fstest.MapFS{
	"index.html":         {Data: []byte("<!doctype html><title>ui</title>")},
	"assets/app-1a2b.js": {Data: []byte("export{}")},
	"favicon.svg":        {Data: []byte("<svg/>")},
	".gitkeep":           {Data: []byte("")},
}

func testAPI() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /api/v1/devices/{deviceId}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "device")
	})
	mux.HandleFunc("POST /api/v1/echo", func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			testProblem(w, r, http.StatusRequestEntityTooLarge, CodePayloadTooLarge)
		case err != nil:
			w.WriteHeader(http.StatusBadRequest)
		default:
			_, _ = io.WriteString(w, strings.Repeat("x", int(min(n, 1))))
		}
	})
	// Reads the body and writes nothing: the middleware must answer.
	mux.HandleFunc("POST /api/v1/silent", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "a=b")
		_, _ = io.Copy(io.Discard, r.Body)
	})
	mux.HandleFunc("GET /api/v1/panic", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Set-Cookie", "a=b")
		panic("boom password=hunter2")
	})
	mux.HandleFunc("GET /api/v1/panic-late", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "partial")
		panic("late")
	})
	return mux
}

func testOptions(t *testing.T, logs io.Writer) Options {
	t.Helper()
	return Options{
		HTTPSAddr:    "127.0.0.1:0",
		RedirectAddr: "127.0.0.1:0",
		TLS:          config.TLS{Hosts: []string{"localhost", "127.0.0.1", "::1"}},
		DataDir:      t.TempDir(),
		Logger:       logging.New(logs, logging.Options{}),
		Problem:      testProblem,
		API:          testAPI(),
		UI:           testUI,
	}
}

func newServer(t *testing.T, o Options) *Server {
	t.Helper()
	s, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// start runs s and returns a function that stops it and returns Run's error.
func start(t *testing.T, s *Server) func() error {
	t.Helper()
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	stop := sync.OnceValue(func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			return errors.New("Run did not return")
		}
	})
	t.Cleanup(func() { _ = stop() })
	return stop
}

// trusting returns a client that trusts exactly the generated certificate.
func trusting(t *testing.T, dataDir string) *http.Client {
	t.Helper()
	pem, err := os.ReadFile(filepath.Join(dataDir, tlsDir, certName))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		t.Fatal("no certificate")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr, Timeout: 10 * time.Second}
}

func serve(s *Server, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestHTTPSListenerAndTLSVersions(t *testing.T) {
	o := testOptions(t, &syncBuffer{})
	s := newServer(t, o)
	start(t, s)
	client := trusting(t, o.DataDir)
	resp, err := client.Get("https://" + s.HTTPSAddr().String() + "/health")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.TLS.Version < tls.VersionTLS12 {
		t.Fatalf("status %d, TLS %x", resp.StatusCode, resp.TLS.Version)
	}
	if got := fingerprint(resp.TLS.PeerCertificates[0].Raw); got != s.CertificateFingerprint() {
		t.Errorf("served %s, reported %s", got, s.CertificateFingerprint())
	}

	conn, err := tls.Dial("tcp", s.HTTPSAddr().String(), &tls.Config{
		InsecureSkipVerify: true, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11,
	})
	if err == nil {
		_ = conn.Close()
		t.Fatal("TLS 1.1 handshake accepted")
	}
	// The refusal must come from the server, not from the client's own limits.
	if !strings.Contains(err.Error(), "remote error") {
		t.Errorf("not refused by the server: %v", err)
	}
}

func TestRedirectListenerNeverServesContent(t *testing.T) {
	logs := &syncBuffer{}
	o := testOptions(t, logs)
	o.API = http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("API reached over HTTP") })
	s := newServer(t, o)
	start(t, s)
	_, port, _ := net.SplitHostPort(s.HTTPSAddr().String())
	client := &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for _, c := range []struct{ method, url, host, want string }{
		{"GET", "/", "", "https://127.0.0.1:" + port + "/"},
		{"GET", "/health", "onm.example.net", "https://onm.example.net:" + port + "/health"},
		{"POST", "/api/v1/echo?q=s3cr3t", "[2001:db8::1]:80", "https://[2001:db8::1]:" + port + "/api/v1/echo?q=s3cr3t"},
		{"GET", "//other.example.net/x", "", "https://127.0.0.1:" + port + "//other.example.net/x"},
		{"GET", "/assets/app-1a2b.js", "bad host\"", ""},
		{"GET", "/", "user@other.example.net", ""},
	} {
		req, err := http.NewRequest(c.method, "http://"+s.RedirectAddr().String()+c.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = c.host
		resp, err := client.Do(req)
		if err != nil {
			// The client itself may refuse to send an invalid Host.
			if c.want == "" {
				continue
			}
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		want := http.StatusTemporaryRedirect
		if c.want == "" {
			want = http.StatusBadRequest
		}
		if resp.StatusCode != want || resp.Header.Get("Location") != c.want {
			t.Errorf("%s %s host %q: %d %q, want %d %q", c.method, c.url, c.host,
				resp.StatusCode, resp.Header.Get("Location"), want, c.want)
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control %q", c.url, resp.Header.Get("Cache-Control"))
		}
		if want == http.StatusTemporaryRedirect && len(body) != 0 {
			t.Errorf("%s: body %q", c.url, body)
		}
		if resp.Header.Get("Content-Security-Policy") != contentSecurityPolicy || resp.Header.Get("Strict-Transport-Security") != "" {
			t.Errorf("%s: headers %v", c.url, resp.Header)
		}
	}
	if out := logs.String(); !strings.Contains(out, `"route":"redirect"`) || strings.Contains(out, "s3cr3t") {
		t.Errorf("access log: %s", out)
	}
}

// The redirect listener has no body limit: a large request is redirected too,
// without its body being asked for.
func TestRedirectIgnoresBodySize(t *testing.T) {
	logs := &syncBuffer{}
	s := newServer(t, testOptions(t, logs))
	start(t, s)
	body := &countingReader{size: 64 << 20}
	req, err := http.NewRequest("POST", "http://"+s.RedirectAddr().String()+"/api/v1/echo", body)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(body.size)
	req.Header.Set("Expect", "100-continue")
	tr := &http.Transport{ExpectContinueTimeout: 10 * time.Second}
	defer tr.CloseIdleConnections()
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusTemporaryRedirect || body.read != 0 {
		t.Errorf("status %d, client sent %d bytes", resp.StatusCode, body.read)
	}
	if out := logs.String(); !strings.Contains(out, `"route":"redirect","status":307`) {
		t.Errorf("access log: %s", out)
	}
}

func TestRedirectPortOverride(t *testing.T) {
	r := httptest.NewRequest("GET", "http://[2001:db8::1]:8080/x", nil)
	w := httptest.NewRecorder()
	redirectHandler("443").ServeHTTP(w, r)
	if got := w.Header().Get("Location"); got != "https://[2001:db8::1]/x" {
		t.Errorf("Location %q", got)
	}
}

func TestTimeoutsAndGracefulShutdown(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	o := testOptions(t, &syncBuffer{})
	o.API = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "finished")
	})
	s := newServer(t, o)
	stop := start(t, s)
	for _, srv := range []*http.Server{s.https, s.redirect} {
		if srv.ReadHeaderTimeout <= 0 || srv.IdleTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout != 0 {
			t.Errorf("timeouts: %v %v %v %v", srv.ReadHeaderTimeout, srv.IdleTimeout, srv.ReadTimeout, srv.WriteTimeout)
		}
	}
	client := trusting(t, o.DataDir)
	body := make(chan string, 1)
	go func() {
		resp, err := client.Get("https://" + s.HTTPSAddr().String() + "/api/v1/slow")
		if err != nil {
			body <- err.Error()
			return
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		body <- string(b)
	}()
	<-entered
	stopped := make(chan error, 1)
	go func() { stopped <- stop() }()
	select {
	case err := <-stopped:
		t.Fatalf("shut down with a request in flight: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if got := <-body; got != "finished" {
		t.Errorf("in-flight request: %q", got)
	}
	if err := <-stopped; err != nil {
		t.Errorf("Run: %v", err)
	}
	if _, err := net.DialTimeout("tcp", s.HTTPSAddr().String(), time.Second); err == nil {
		t.Error("listener still open")
	}
}

func TestShutdownTimeoutCutsRequests(t *testing.T) {
	entered := make(chan struct{})
	o := testOptions(t, &syncBuffer{})
	o.ShutdownTimeout = 100 * time.Millisecond
	o.API = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
	})
	s := newServer(t, o)
	stop := start(t, s)
	client := trusting(t, o.DataDir)
	go func() {
		if resp, err := client.Get("https://" + s.HTTPSAddr().String() + "/api/v1/hang"); err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-entered
	if err := stop(); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Run: %v", err)
	}
}

func TestNewAndListenErrors(t *testing.T) {
	o := testOptions(t, &syncBuffer{})
	o.Problem = nil
	if _, err := New(o); err == nil {
		t.Error("no problem writer accepted")
	}
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	o = testOptions(t, &syncBuffer{})
	o.RedirectAddr = busy.Addr().String()
	s := newServer(t, o)
	if err := s.Run(context.Background()); err == nil {
		t.Error("Run before Listen accepted")
	}
	if err := s.Listen(); err == nil {
		t.Error("busy redirect port accepted")
	}
}

func TestOptionsFromConfig(t *testing.T) {
	cfg, err := config.LoadWith(config.Options{Environ: []string{"ONM_DATA_DIR=/data"}, Warn: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	o := OptionsFromConfig(cfg)
	if o.HTTPSAddr != ":8443" || o.RedirectAddr != ":8080" || o.DataDir != "/data" ||
		o.ShutdownTimeout != 15*time.Second || len(o.TLS.Hosts) != 3 {
		t.Errorf("%+v", o)
	}
}

// The read timeout must not end a long response, such as the event stream.
func TestReadTimeoutSparesStreams(t *testing.T) {
	o := testOptions(t, &syncBuffer{})
	o.API = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = http.NewResponseController(w).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(600 * time.Millisecond):
			_, _ = io.WriteString(w, r.Proto)
		}
	})
	s := newServer(t, o)
	if err := s.Listen(); err != nil {
		t.Fatal(err)
	}
	s.https.ReadTimeout = 100 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	for _, want := range []string{"HTTP/1.1", "HTTP/2.0"} {
		client := trusting(t, o.DataDir)
		client.Transport.(*http.Transport).ForceAttemptHTTP2 = want == "HTTP/2.0"
		resp, err := client.Get("https://" + s.HTTPSAddr().String() + "/api/v1/stream")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || string(body) != want {
			t.Errorf("%s: body %q, error %v", want, body, err)
		}
	}
}
