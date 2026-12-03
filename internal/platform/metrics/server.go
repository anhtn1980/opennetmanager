package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	// Path is the only path served by the management listener.
	Path = "/metrics"
	// DefaultManagementAddr is the default management listen address. Compose
	// must never publish this port (ADR-017, OQ-M1-02).
	DefaultManagementAddr = ":9100"
)

// ManagementHandler serves GET /metrics and answers 404 for every other path.
// It has no authentication: mount it only on the management listener, never on
// the public one (SEC-001).
func (r *Registry) ManagementHandler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET "+Path, promhttp.HandlerFor(r.reg, promhttp.HandlerOpts{MaxRequestsInFlight: 4}))
	return mux
}

// NewManagementServer returns the management server; the caller starts and
// shuts it down. An empty addr means DefaultManagementAddr.
func (r *Registry) NewManagementServer(addr string) *http.Server {
	if addr == "" {
		addr = DefaultManagementAddr
	}
	return &http.Server{
		Addr:              addr,
		Handler:           r.ManagementHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}
