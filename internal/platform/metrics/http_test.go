package metrics

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func assertSeries(t *testing.T, r *Registry, method, route, code string, count int) {
	t.Helper()
	want := fmt.Sprintf("onm_http_request_duration_seconds_count{code=%q,method=%q,route=%q} %d\n", code, method, route, count)
	if body := scrape(t, r); !strings.Contains(body, want) {
		t.Errorf("missing %q", want)
	}
}

func TestMiddlewareUsesRouteTemplate(t *testing.T) {
	r := newRegistry(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/devices/{deviceId}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("example.net/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/empty", func(http.ResponseWriter, *http.Request) {})
	h := r.HTTP().Middleware(nil)(mux)

	for _, target := range []string{
		"/api/v1/devices/0190b3a4-1111-7222-8333-444455556666",
		"/api/v1/devices/secret-name?token=abc",
		"http://example.net/health",
		"/empty",
		"/no/such/192.0.2.1",
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
	}

	assertSeries(t, r, "GET", "/api/v1/devices/{deviceId}", "202", 2)
	assertSeries(t, r, "GET", "/health", "200", 1)
	assertSeries(t, r, "GET", "/empty", "200", 1)
	assertSeries(t, r, "GET", RouteUnmatched, "404", 1)
	body := scrape(t, r)
	for _, raw := range []string{"0190b3a4", "secret-name", "token", "192.0.2.1"} {
		if strings.Contains(body, raw) {
			t.Errorf("raw request data %q leaked into labels", raw)
		}
	}
}

func TestMiddlewareCustomRouteAndPanic(t *testing.T) {
	r := newRegistry(t)
	h := r.HTTP().Middleware(func(*http.Request) string { return "/boom" })(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("boom")
		}))
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/boom", nil))
	}()
	assertSeries(t, r, "POST", "/boom", "500", 1)
}

func TestMiddlewareStatusAndFlush(t *testing.T) {
	r := newRegistry(t)
	h := r.HTTP().Middleware(func(*http.Request) string { return "/stream" })(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusEarlyHints)
			w.(http.Flusher).Flush()
			w.WriteHeader(http.StatusTeapot) // superfluous: headers are already sent
		}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stream", nil))
	if !rec.Flushed {
		t.Error("Flush not forwarded")
	}
	assertSeries(t, r, "GET", "/stream", "200", 1)
}

func TestRouteLabel(t *testing.T) {
	h := newRegistry(t).HTTP()
	for _, ok := range []string{
		"/", "/health", "/api/v1/devices/{deviceId}", "/assets/", "/files/{path...}",
		"/{$}", "/.well-known/x", "/api/v1/job-runs/{jobRunId}/cancel",
	} {
		if got := h.routeLabel(ok); got != ok {
			t.Errorf("routeLabel(%q) = %q", ok, got)
		}
	}
	for _, raw := range []string{
		"health", "/devices/42", "/ip/192.0.2.1", "/ip/2001:db8::1",
		"/d/0190b3a4-1111-7222-8333-444455556666", "/d/abcdefabcdefabcdef",
		"/mac/aa-bb-cc-dd-ee-ff", "/mac/aabb.ccdd.eeff", "/a?b=c", "/a b", "/a//b",
		"/x{id}", "/" + strings.Repeat("a", maxRouteLen),
	} {
		if got := h.routeLabel(raw); got != RouteOther {
			t.Errorf("routeLabel(%q) = %q, want %q", raw, got, RouteOther)
		}
	}
	if got := h.routeLabel(""); got != RouteUnmatched {
		t.Errorf("empty route = %q", got)
	}
}

func TestRouteLimit(t *testing.T) {
	h := newRegistry(t).HTTP()
	for i := range maxRoutes {
		h.routeLabel(fmt.Sprintf("/r%d", i))
	}
	if got := h.routeLabel("/one-more"); got != RouteOther {
		t.Errorf("over the limit = %q", got)
	}
	if got := h.routeLabel("/r0"); got != "/r0" {
		t.Errorf("known route = %q", got)
	}
}

func TestObserveBoundsMethodAndCode(t *testing.T) {
	r := newRegistry(t)
	r.HTTP().Observe("BREW", "/health", 9999, 0)
	assertSeries(t, r, RouteOther, "/health", RouteOther, 1)
}
