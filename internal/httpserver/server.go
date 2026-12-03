// Package httpserver is the transport layer of onm-server: the HTTPS listener,
// the redirect-only HTTP listener, the TLS bootstrap, the transport middleware
// and static serving of the embedded UI. See README.md (SPEC-004 SEC-016,
// SEC-017, SEC-018).
package httpserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

// Problem codes of api/openapi.yaml (x-onm-problem-types) that this package emits.
const (
	CodeNotFound        = "not-found"
	CodePayloadTooLarge = "payload-too-large"
	CodeInternalError   = "internal-error"
)

// DefaultBodyLimit is the request body limit of SEC-018.
const DefaultBodyLimit int64 = 1 << 20

// Listener limits. There is deliberately no write timeout: the event stream
// (SPEC-005 §3.6) is long-lived.
const (
	readHeaderTimeout = 10 * time.Second
	// readTimeout bounds the time a client may take to send a request.
	readTimeout            = 60 * time.Second
	idleTimeout            = 120 * time.Second
	maxHeaderBytes         = 64 << 10
	defaultShutdownTimeout = 15 * time.Second
)

// ProblemWriter writes an RFC 9457 error response. The correlation id is in the
// request context (logging.CorrelationID). Implementations must send status and
// must not add internal details (SEC-018).
type ProblemWriter interface {
	WriteProblem(w http.ResponseWriter, r *http.Request, status int, code string)
}

// ProblemWriterFunc adapts a function to ProblemWriter.
type ProblemWriterFunc func(w http.ResponseWriter, r *http.Request, status int, code string)

// WriteProblem implements ProblemWriter.
func (f ProblemWriterFunc) WriteProblem(w http.ResponseWriter, r *http.Request, status int, code string) {
	f(w, r, status, code)
}

// Options configures New.
type Options struct {
	// HTTPSAddr is the HTTPS listen address (host:port). Required.
	HTTPSAddr string
	// RedirectAddr is the redirect-only HTTP listen address; empty disables it.
	RedirectAddr string
	// RedirectPort is the HTTPS port named in redirects, if the published port
	// differs from the one in HTTPSAddr. Empty means the HTTPS listener's port.
	RedirectPort string
	// TLS names the operator certificate, or the hosts of the generated one.
	TLS config.TLS
	// DataDir receives the generated certificate (in its "tls" subdirectory).
	DataDir string
	// ShutdownTimeout limits graceful shutdown; 0 means 15s.
	ShutdownTimeout time.Duration

	// Logger should come from logging.New; nil logs JSON to stdout.
	Logger *slog.Logger
	// Problem writes error responses. Required.
	Problem ProblemWriter
	// API serves /api, /api/*, /health and /ready; nil answers 404.
	API http.Handler
	// UI is the built web application with index.html at its root; nil answers 404.
	UI fs.FS

	// BodyLimit overrides the body limit per request (SEC-018: larger limits
	// only on import endpoints). It runs before routing and authentication. A
	// result <= 0 means DefaultBodyLimit.
	BodyLimit func(*http.Request) int64
	// Route returns the route template of an API request for the access log,
	// after it was served; it must never return a request path. Nil uses the
	// pattern set by http.ServeMux, which is lost if a handler between this
	// package and the mux replaces the request (r.WithContext, r.Clone).
	Route func(*http.Request) string
}

// OptionsFromConfig copies the transport settings of c; the caller adds Logger,
// Problem, API and UI.
func OptionsFromConfig(c *config.Config) Options {
	return Options{
		HTTPSAddr:       c.Listen.HTTPS,
		RedirectAddr:    c.Listen.HTTPRedirect,
		TLS:             c.TLS,
		DataDir:         c.DataDir,
		ShutdownTimeout: c.HTTP.ShutdownTimeout,
	}
}

// Server runs the two public listeners. Call New, Listen, then Run.
type Server struct {
	opts    Options
	log     *slog.Logger
	cert    certificate
	handler http.Handler

	https, redirect     *http.Server
	httpsLn, redirectLn net.Listener
}

// New loads or generates the certificate and builds the handlers. It logs the
// certificate fingerprint (SEC-016).
func New(o Options) (*Server, error) {
	if o.Problem == nil {
		return nil, errors.New("httpserver: a problem writer is required")
	}
	if o.HTTPSAddr == "" {
		return nil, errors.New("httpserver: an HTTPS listen address is required")
	}
	if o.ShutdownTimeout <= 0 {
		o.ShutdownTimeout = defaultShutdownTimeout
	}
	if o.Logger == nil {
		o.Logger = logging.New(os.Stdout, logging.Options{Component: "httpserver"})
	}
	cert, err := loadCertificate(o.TLS, o.DataDir, o.Logger, time.Now())
	if err != nil {
		return nil, fmt.Errorf("httpserver: %w", err)
	}
	announce(o.Logger, "TLS certificate ready",
		"tls_certificate_sha256", cert.fingerprint,
		"operator_certificate", cert.operator,
		"generated_now", cert.generated)

	s := &Server{opts: o, log: o.Logger, cert: cert}
	s.handler = s.chain(cert.operator, s.limitBody(s.dispatch()))
	return s, nil
}

// announce writes an info record whatever the configured log level: the
// fingerprint is the only first-use check of a self-signed certificate and must
// reach the console (SEC-016, RR-07). Handing the record to the handler skips
// the level filter but keeps redaction and the logger's attributes.
func announce(log *slog.Logger, msg string, args ...any) {
	r := slog.NewRecord(time.Now(), slog.LevelInfo, msg, 0)
	r.Add(args...)
	_ = log.Handler().Handle(context.Background(), r)
}

// CertificateFingerprint is the SHA-256 fingerprint of the serving certificate
// as colon-separated upper-case hex (SystemInfo.tls_certificate_sha256).
func (s *Server) CertificateFingerprint() string { return s.cert.fingerprint }

// Handler is the handler of the HTTPS listener, with all middleware.
func (s *Server) Handler() http.Handler { return s.handler }

// Listen binds both listeners.
func (s *Server) Listen() error {
	ln, err := net.Listen("tcp", s.opts.HTTPSAddr)
	if err != nil {
		return fmt.Errorf("httpserver: https listener: %w", err)
	}
	s.httpsLn = ln
	s.https = s.newHTTPServer(s.handler)
	s.https.TLSConfig = &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{s.cert.tls},
	}
	if s.opts.RedirectAddr == "" {
		return nil
	}
	rln, err := net.Listen("tcp", s.opts.RedirectAddr)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("httpserver: redirect listener: %w", err)
	}
	port := s.opts.RedirectPort
	if port == "" {
		_, port, _ = net.SplitHostPort(ln.Addr().String())
	}
	s.redirectLn = rln
	// No body limit: the redirect never reads the body and only redirects.
	s.redirect = s.newHTTPServer(s.chain(false, redirectHandler(port)))
	return nil
}

// HTTPSAddr is the bound HTTPS address; nil before Listen.
func (s *Server) HTTPSAddr() net.Addr { return addr(s.httpsLn) }

// RedirectAddr is the bound redirect address; nil if there is none.
func (s *Server) RedirectAddr() net.Addr { return addr(s.redirectLn) }

func addr(l net.Listener) net.Addr {
	if l == nil {
		return nil
	}
	return l.Addr()
}

func (s *Server) newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          log.New(errorLog{s.log}, "", 0),
		// Without this net/http answers "OPTIONS *" itself, with no headers.
		DisableGeneralOptionsHandler: true,
	}
}

// Run serves until ctx is done or a listener fails, then shuts both servers
// down. Requests still running after the shutdown timeout are cut off, and Run
// returns an error.
func (s *Server) Run(ctx context.Context) error {
	if s.https == nil {
		return errors.New("httpserver: Run called before Listen")
	}
	servers := []*http.Server{s.https}
	failed := make(chan error, 2)
	go func() { failed <- s.https.ServeTLS(s.httpsLn, "", "") }()
	s.log.Info("listening", "scheme", "https", "address", s.httpsLn.Addr().String())
	if s.redirect != nil {
		servers = append(servers, s.redirect)
		go func() { failed <- s.redirect.Serve(s.redirectLn) }()
		s.log.Info("listening", "scheme", "http", "address", s.redirectLn.Addr().String())
	}

	var result error
	select {
	case <-ctx.Done():
	case err := <-failed:
		result = fmt.Errorf("httpserver: serve: %w", err)
	}

	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.opts.ShutdownTimeout)
	defer cancel()
	done := make(chan error, len(servers))
	for _, srv := range servers {
		go func() {
			err := srv.Shutdown(stop)
			if err != nil {
				_ = srv.Close()
			}
			done <- err
		}()
	}
	for range servers {
		if err := <-done; err != nil {
			result = errors.Join(result, fmt.Errorf("httpserver: shutdown: %w", err))
		}
	}
	return result
}

// errorLog forwards the messages of net/http as data under a constant message.
type errorLog struct{ log *slog.Logger }

func (e errorLog) Write(p []byte) (int, error) {
	detail := strings.TrimSpace(string(p))
	// Handshake failures are routine with a self-signed certificate.
	level := slog.LevelWarn
	if strings.HasPrefix(detail, "http: TLS handshake error") {
		level = slog.LevelDebug
	}
	e.log.Log(context.Background(), level, "net/http server error", "detail", detail)
	return len(p), nil
}
