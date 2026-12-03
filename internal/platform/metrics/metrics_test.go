package metrics

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/version"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func newRegistry(t *testing.T) *Registry {
	t.Helper()
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func scrape(t *testing.T, r *Registry) string {
	t.Helper()
	rec := httptest.NewRecorder()
	r.ManagementHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", Path, rec.Code)
	}
	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestExpositionParses(t *testing.T) {
	r := newRegistry(t)
	srv := httptest.NewServer(r.ManagementHandler())
	defer srv.Close()

	info := version.Get()
	want := `# HELP onm_build_info Build information; the value is always 1.
# TYPE onm_build_info gauge
onm_build_info{commit="` + info.Commit + `",go_version="` + info.GoVersion + `",version="` + info.Version + `"} 1
`
	// ScrapeAndCompare parses the whole response with the Prometheus text parser.
	if err := testutil.ScrapeAndCompare(srv.URL+Path, strings.NewReader(want), "onm_build_info"); err != nil {
		t.Fatal(err)
	}
}

func TestHandlerReturnsOnlyKnownFamilies(t *testing.T) {
	r := newRegistry(t)
	if _, err := r.Security(); err != nil {
		t.Fatal(err)
	}
	r.HTTP().Observe(http.MethodGet, "/health", http.StatusOK, 0)

	seen := map[string]bool{}
	for _, line := range strings.Split(scrape(t, r), "\n") {
		if line == "" || strings.HasPrefix(line, "# HELP ") {
			continue
		}
		name := line
		if rest, ok := strings.CutPrefix(line, "# TYPE "); ok {
			name = rest
		}
		prefix, _, _ := strings.Cut(name, "_")
		if prefix != "onm" && prefix != "go" && prefix != "process" {
			t.Errorf("unexpected metric line %q", line)
		}
		seen[prefix] = true
	}
	want := []string{"onm", "go"}
	if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		want = append(want, "process")
	}
	for _, p := range want {
		if !seen[p] {
			t.Errorf("no %s_* metrics exposed", p)
		}
	}
}

func TestManagementHandlerServesOnlyMetrics(t *testing.T) {
	h := newRegistry(t).ManagementHandler()
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/", http.StatusNotFound},
		{http.MethodGet, "/health", http.StatusNotFound},
		{http.MethodGet, "/debug/pprof/", http.StatusNotFound},
		{http.MethodPost, Path, http.StatusMethodNotAllowed},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

func TestNotMountedOnDefaultMux(t *testing.T) {
	newRegistry(t)
	if _, pattern := http.DefaultServeMux.Handler(httptest.NewRequest(http.MethodGet, Path, nil)); pattern != "" {
		t.Fatalf("%s is mounted on http.DefaultServeMux as %q", Path, pattern)
	}
}

func TestManagementServerDefaults(t *testing.T) {
	r := newRegistry(t)
	s := r.NewManagementServer("")
	if s.Addr != ":9100" || s.Handler == nil || s.ReadHeaderTimeout <= 0 {
		t.Fatalf("unexpected server: addr=%q readHeaderTimeout=%v", s.Addr, s.ReadHeaderTimeout)
	}
	if got := r.NewManagementServer("127.0.0.1:9999").Addr; got != "127.0.0.1:9999" {
		t.Fatalf("Addr = %q", got)
	}
}

func TestLabelAllowList(t *testing.T) {
	r := newRegistry(t)
	for _, label := range []string{"device_id", "ip", "path", "user", "le"} {
		o := Opts{Name: "onm_x_total", Help: "x", Labels: []string{"reason", label}}
		if _, err := r.NewCounterVec(o); !errors.Is(err, ErrLabelNotAllowed) {
			t.Errorf("counter label %q: err = %v", label, err)
		}
		o.Name = "onm_x"
		if _, err := r.NewGaugeVec(o); !errors.Is(err, ErrLabelNotAllowed) {
			t.Errorf("gauge label %q: err = %v", label, err)
		}
		if _, err := r.NewHistogramVec(o); !errors.Is(err, ErrLabelNotAllowed) {
			t.Errorf("histogram label %q: err = %v", label, err)
		}
	}
	if _, err := r.NewCounterVec(Opts{Name: "onm_x_total", Help: "x", Labels: AllowedLabels()}); err != nil {
		t.Fatalf("allowed labels rejected: %v", err)
	}
}

func TestNamingRules(t *testing.T) {
	r := newRegistry(t)
	for _, name := range []string{"", "onm_", "requests_total", "go_x_total", "onm__x_total", "onm_X_total", "onm_x-y_total", "onm_x"} {
		if _, err := r.NewCounter(Opts{Name: name, Help: "x"}); !errors.Is(err, ErrInvalidName) {
			t.Errorf("counter %q: err = %v", name, err)
		}
	}
	if _, err := r.NewGauge(Opts{Name: "onm_x_total", Help: "x"}); !errors.Is(err, ErrInvalidName) {
		t.Errorf("gauge ending in _total: err = %v", err)
	}
	if _, err := r.NewHistogram(Opts{Name: "x_seconds", Help: "x"}); !errors.Is(err, ErrInvalidName) {
		t.Errorf("histogram without prefix: err = %v", err)
	}
	if _, err := r.NewGauge(Opts{Name: "onm_x"}); err == nil {
		t.Error("missing help accepted")
	}
	if _, err := r.NewGauge(Opts{Name: "onm_x", Help: "x", Labels: []string{"table"}}); err == nil {
		t.Error("labels accepted by a constructor without labels")
	}
}

func TestSpecNamesAccepted(t *testing.T) {
	r := newRegistry(t)
	// SPEC-001 §6.4
	for name, labels := range map[string][]string{
		"onm_db_table_bytes":     {"table"},
		"onm_partition_count":    {"parent"},
		"onm_rollup_lag_seconds": {"family"},
		"onm_job_queue_depth":    {"kind", "status"},
	} {
		if _, err := r.NewGaugeVec(Opts{Name: name, Help: "x", Labels: labels}); err != nil {
			t.Error(err)
		}
	}
	for name, labels := range map[string][]string{
		"onm_partition_drop_total":         {"parent"},
		"onm_metric_write_rows_total":      {"family"},
		"onm_metric_rejected_total":        {"reason"},
		"onm_retention_deleted_rows_total": {"table"},
		"onm_maintenance_failures_total":   {"task"},
	} {
		if _, err := r.NewCounterVec(Opts{Name: name, Help: "x", Labels: labels}); err != nil {
			t.Error(err)
		}
	}
}

func TestDuplicateRegistration(t *testing.T) {
	r := newRegistry(t)
	o := Opts{Name: "onm_x_total", Help: "x"}
	if _, err := r.NewCounter(o); err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewCounter(o); err == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestSecurityMetrics(t *testing.T) {
	r := newRegistry(t)
	s, err := r.Security()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := r.Security(); err != nil || again != s {
		t.Fatalf("second call: %p %v, want %p", again, err, s)
	}
	if got := testutil.ToFloat64(s.AuditChainStatus); got != AuditChainUnknown {
		t.Fatalf("initial audit chain status = %v", got)
	}
	s.AuthLoginFailures.Inc()
	s.AuthThrottled.Inc()
	s.EgressBlocked.Inc()
	s.ScopeViolationRejections.Inc()
	s.IngestDropped.WithLabelValues("syslog", "rate_limit").Inc()
	s.PluginRestarts.WithLabelValues("example").Inc()
	s.PluginRejectedOutputs.WithLabelValues("example", "oversize").Inc()
	s.AuditChainStatus.Set(AuditChainOK)

	body := scrape(t, r)
	for _, want := range []string{
		"onm_auth_login_failures_total 1",
		"onm_auth_throttled_total 1",
		"onm_egress_blocked_total 1",
		"onm_scope_violation_rejections_total 1",
		`onm_ingest_dropped_total{kind="syslog",reason="rate_limit"} 1`,
		`onm_plugin_restarts_total{plugin="example"} 1`,
		`onm_plugin_rejected_outputs_total{plugin="example",reason="oversize"} 1`,
		"onm_audit_chain_status 1",
	} {
		if !strings.Contains(body, "\n"+want+"\n") {
			t.Errorf("missing %q", want)
		}
	}
}

func TestSecurityNameConflict(t *testing.T) {
	r := newRegistry(t)
	if _, err := r.NewCounter(Opts{Name: "onm_auth_throttled_total", Help: "x"}); err != nil {
		t.Fatal(err)
	}
	if s, err := r.Security(); err == nil || s != nil {
		t.Fatalf("Security() = %v, %v; want an error", s, err)
	}
}
