package metrics

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	// RouteUnmatched labels requests that matched no route.
	RouteUnmatched = "unmatched"
	// RouteOther replaces values that are not acceptable route templates.
	RouteOther = "other"

	// maxRoutes bounds the number of distinct route label values.
	maxRoutes   = 500
	maxRouteLen = 200
)

var (
	// A literal segment starts with a letter (optionally after a dot), so
	// numbers and IPv4 addresses are rejected.
	literalRE  = regexp.MustCompile(`^\.?[A-Za-z][A-Za-z0-9._-]*$`)
	wildcardRE = regexp.MustCompile(`^\{(\$|[A-Za-z_][A-Za-z0-9_]*(\.\.\.)?)\}$`)
	// identifierRE matches UUIDs, long hex strings and MAC addresses.
	identifierRE = regexp.MustCompile(`(?i)^([0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}|[0-9a-f]{16,}|[0-9a-f]{2}(-[0-9a-f]{2}){5}|[0-9a-f]{4}(\.[0-9a-f]{4}){2})$`)
)

// HTTP holds the HTTP server metrics.
type HTTP struct {
	duration *prometheus.HistogramVec

	mu     sync.Mutex
	routes map[string]struct{}
}

func newHTTP(r *Registry) (*HTTP, error) {
	d, err := r.NewHistogramVec(Opts{
		Name:   "onm_http_request_duration_seconds",
		Help:   "Duration of HTTP requests by method, route template and status code.",
		Labels: []string{"method", "route", "code"},
	})
	if err != nil {
		return nil, err
	}
	return &HTTP{duration: d, routes: map[string]struct{}{}}, nil
}

// Observe records one request. route must be a route template such as
// "/api/v1/devices/{deviceId}", never a request path. An empty route is
// recorded as RouteUnmatched; a value that looks like a raw path or exceeds the
// route limit is recorded as RouteOther. The check is a safety net: it cannot
// recognise every raw value (for example a user name).
func (h *HTTP) Observe(method, route string, status int, d time.Duration) {
	code := RouteOther
	if status >= 100 && status <= 599 {
		code = strconv.Itoa(status)
	}
	h.duration.WithLabelValues(methodLabel(method), h.routeLabel(route), code).Observe(d.Seconds())
}

// Middleware records every request passing through it. route returns the route
// template after the request was served; nil means the pattern set by
// http.ServeMux. With nil, handlers between this middleware and the mux must
// not replace the request (r.WithContext, r.Clone), or the pattern is lost.
func (h *HTTP) Middleware(route func(*http.Request) string) func(http.Handler) http.Handler {
	if route == nil {
		route = patternRoute
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			returned := false
			defer func() {
				status := sw.status
				switch {
				case status != 0:
				case returned:
					status = http.StatusOK
				default: // the handler panicked before writing a header
					status = http.StatusInternalServerError
				}
				h.Observe(r.Method, route(r), status, time.Since(start))
			}()
			next.ServeHTTP(sw, r)
			returned = true
		})
	}
}

// patternRoute strips the optional method and host from r.Pattern.
func patternRoute(r *http.Request) string {
	p := r.Pattern
	if i := strings.LastIndexAny(p, " \t"); i >= 0 {
		p = p[i+1:]
	}
	if i := strings.IndexByte(p, '/'); i > 0 {
		p = p[i:]
	}
	return p
}

func (h *HTTP) routeLabel(route string) string {
	if route == "" || route == RouteUnmatched {
		return RouteUnmatched
	}
	if !isTemplate(route) {
		return RouteOther
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.routes[route]; !ok {
		if len(h.routes) >= maxRoutes {
			return RouteOther
		}
		h.routes[route] = struct{}{}
	}
	return route
}

func isTemplate(route string) bool {
	if len(route) > maxRouteLen || !strings.HasPrefix(route, "/") {
		return false
	}
	segments := strings.Split(route[1:], "/")
	for i, s := range segments {
		switch {
		case s == "" && i == len(segments)-1: // "/" or a trailing slash
		case wildcardRE.MatchString(s):
		case literalRE.MatchString(s) && !identifierRE.MatchString(s):
		default:
			return false
		}
	}
	return true
}

func methodLabel(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	}
	return RouteOther
}

// statusWriter remembers the final status code.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 && (code >= http.StatusOK || code == http.StatusSwitchingProtocols) {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Flush supports streaming handlers that assert http.Flusher.
func (w *statusWriter) Flush() {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
