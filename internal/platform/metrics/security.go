package metrics

import "github.com/prometheus/client_golang/prometheus"

// Values of onm_audit_chain_status.
const (
	AuditChainUnknown float64 = -1 // not verified since start-up
	AuditChainBroken  float64 = 0
	AuditChainOK      float64 = 1
)

// Security holds the security metrics listed in SPEC-004 §6. Owning modules
// only call Inc (or Set for the audit chain). Metrics with labels appear on
// /metrics only after their first label value is used.
type Security struct {
	AuthLoginFailures        prometheus.Counter
	AuthThrottled            prometheus.Counter
	IngestDropped            *prometheus.CounterVec // kind (syslog, trap), reason
	EgressBlocked            prometheus.Counter
	PluginRestarts           *prometheus.CounterVec // plugin
	PluginRejectedOutputs    *prometheus.CounterVec // plugin, reason
	ScopeViolationRejections prometheus.Counter     // should stay zero
	AuditChainStatus         prometheus.Gauge       // AuditChain* values
}

// Security registers the security metrics on first use and returns the same
// set on every later call, so any module may call it.
func (r *Registry) Security() (*Security, error) {
	r.securityOnce.Do(func() { r.security, r.securityErr = newSecurity(r) })
	return r.security, r.securityErr
}

func newSecurity(r *Registry) (*Security, error) {
	var (
		s     Security
		first error
	)
	keep := func(err error) {
		if first == nil {
			first = err
		}
	}
	counter := func(name, help string) prometheus.Counter {
		c, err := r.NewCounter(Opts{Name: name, Help: help})
		keep(err)
		return c
	}
	vec := func(name, help string, labels ...string) *prometheus.CounterVec {
		c, err := r.NewCounterVec(Opts{Name: name, Help: help, Labels: labels})
		keep(err)
		return c
	}

	s.AuthLoginFailures = counter("onm_auth_login_failures_total", "Failed login attempts.")
	s.AuthThrottled = counter("onm_auth_throttled_total", "Requests rejected by authentication throttling.")
	s.IngestDropped = vec("onm_ingest_dropped_total", "Dropped syslog and trap messages.", "kind", "reason")
	s.EgressBlocked = counter("onm_egress_blocked_total", "Blocked egress attempts.")
	s.PluginRestarts = vec("onm_plugin_restarts_total", "Plugin process restarts.", "plugin")
	s.PluginRejectedOutputs = vec("onm_plugin_rejected_outputs_total", "Rejected plugin outputs.", "plugin", "reason")
	s.ScopeViolationRejections = counter("onm_scope_violation_rejections_total", "Targets rejected for being outside the discovery scope; should stay zero.")

	status, err := r.NewGauge(Opts{
		Name: "onm_audit_chain_status",
		Help: "Audit hash chain verification: 1 intact, 0 broken, -1 not yet verified.",
	})
	keep(err)
	if first != nil {
		return nil, first
	}
	status.Set(AuditChainUnknown)
	s.AuditChainStatus = status
	return &s, nil
}
