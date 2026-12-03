// Package metrics owns the Prometheus registry of onm-server.
//
// Modules create their metrics through the Registry constructors, which enforce
// the naming and cardinality rules:
//
//   - every name starts with "onm_"; counters end in "_total", other types do not;
//   - label names come from a fixed allow-list (AllowedLabels). Label values must
//     come from small closed sets: never IDs, addresses, user names or raw paths.
//
// /metrics is unauthenticated and therefore must only be served by the separate
// management listener (ADR-017, OQ-M1-02), never by the public one (SEC-001).
package metrics

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/anhtn1980/opennetmanager/internal/version"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// Prefix is mandatory for every metric created through a Registry.
const Prefix = "onm_"

var (
	// ErrInvalidName reports a metric name that breaks the naming rules.
	ErrInvalidName = errors.New("metrics: invalid metric name")
	// ErrLabelNotAllowed reports a label name outside the allow-list.
	ErrLabelNotAllowed = errors.New("metrics: label not allowed")

	nameRE = regexp.MustCompile(`^onm(_[a-z0-9]+)+$`)

	// allowedLabels is the cardinality allow-list. Adding a name is a reviewed
	// change to this package: its values must form a small, bounded set.
	allowedLabels = []string{
		"code",       // HTTP status code
		"commit",     // onm_build_info
		"family",     // metric family (SPEC-001 §6.4)
		"go_version", // onm_build_info
		"kind",       // job kind, message kind
		"method",     // HTTP method
		"parent",     // partitioned parent table
		"plugin",     // installed plugin key
		"reason",     // enumerated reason
		"route",      // HTTP route template
		"status",     // enumerated state
		"table",      // database table
		"task",       // maintenance task
		"version",    // onm_build_info
	}
)

// AllowedLabels returns the label names accepted by the constructors.
func AllowedLabels() []string { return slices.Clone(allowedLabels) }

// Opts describes a metric. Name is the full name including the "onm_" prefix.
// Constant labels and namespaces are deliberately not supported.
type Opts struct {
	Name    string
	Help    string
	Labels  []string  // only for the *Vec constructors
	Buckets []float64 // histograms only; nil means prometheus.DefBuckets
}

// Registry wraps a private Prometheus registry. The zero value is not usable.
type Registry struct {
	reg  *prometheus.Registry
	http *HTTP

	securityOnce sync.Once
	security     *Security
	securityErr  error
}

// New returns a registry holding the Go runtime and process collectors,
// onm_build_info and the HTTP server histograms.
func New() (*Registry, error) {
	r := &Registry{reg: prometheus.NewRegistry()}
	for _, c := range []prometheus.Collector{
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	} {
		if err := r.reg.Register(c); err != nil {
			return nil, fmt.Errorf("metrics: register runtime collector: %w", err)
		}
	}

	build, err := r.NewGaugeVec(Opts{
		Name:   "onm_build_info",
		Help:   "Build information; the value is always 1.",
		Labels: []string{"version", "commit", "go_version"},
	})
	if err != nil {
		return nil, err
	}
	info := version.Get()
	build.WithLabelValues(info.Version, info.Commit, info.GoVersion).Set(1)

	if r.http, err = newHTTP(r); err != nil {
		return nil, err
	}
	return r, nil
}

// HTTP returns the HTTP server metrics.
func (r *Registry) HTTP() *HTTP { return r.http }

// NewCounter registers a counter without labels.
func (r *Registry) NewCounter(o Opts) (prometheus.Counter, error) {
	if err := check(o, true, false); err != nil {
		return nil, err
	}
	return register(r, o, prometheus.NewCounter(prometheus.CounterOpts{Name: o.Name, Help: o.Help}))
}

// NewCounterVec registers a counter with allow-listed labels.
func (r *Registry) NewCounterVec(o Opts) (*prometheus.CounterVec, error) {
	if err := check(o, true, true); err != nil {
		return nil, err
	}
	return register(r, o, prometheus.NewCounterVec(prometheus.CounterOpts{Name: o.Name, Help: o.Help}, o.Labels))
}

// NewGauge registers a gauge without labels.
func (r *Registry) NewGauge(o Opts) (prometheus.Gauge, error) {
	if err := check(o, false, false); err != nil {
		return nil, err
	}
	return register(r, o, prometheus.NewGauge(prometheus.GaugeOpts{Name: o.Name, Help: o.Help}))
}

// NewGaugeVec registers a gauge with allow-listed labels.
func (r *Registry) NewGaugeVec(o Opts) (*prometheus.GaugeVec, error) {
	if err := check(o, false, true); err != nil {
		return nil, err
	}
	return register(r, o, prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: o.Name, Help: o.Help}, o.Labels))
}

// NewHistogram registers a histogram without labels.
func (r *Registry) NewHistogram(o Opts) (prometheus.Histogram, error) {
	if err := check(o, false, false); err != nil {
		return nil, err
	}
	return register(r, o, prometheus.NewHistogram(prometheus.HistogramOpts{Name: o.Name, Help: o.Help, Buckets: o.Buckets}))
}

// NewHistogramVec registers a histogram with allow-listed labels.
func (r *Registry) NewHistogramVec(o Opts) (*prometheus.HistogramVec, error) {
	if err := check(o, false, true); err != nil {
		return nil, err
	}
	return register(r, o, prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: o.Name, Help: o.Help, Buckets: o.Buckets}, o.Labels))
}

func check(o Opts, counter, vec bool) error {
	if !nameRE.MatchString(o.Name) {
		return fmt.Errorf("%w: %q must match %s", ErrInvalidName, o.Name, nameRE)
	}
	if strings.HasSuffix(o.Name, "_total") != counter {
		return fmt.Errorf("%w: %q: counters, and only counters, end in _total", ErrInvalidName, o.Name)
	}
	if o.Help == "" {
		return fmt.Errorf("metrics: %s: help text is required", o.Name)
	}
	if !vec && len(o.Labels) > 0 {
		return fmt.Errorf("metrics: %s: use the Vec constructor for labels", o.Name)
	}
	for _, l := range o.Labels {
		if !slices.Contains(allowedLabels, l) {
			return fmt.Errorf("%w: %s: %q", ErrLabelNotAllowed, o.Name, l)
		}
	}
	return nil
}

func register[C prometheus.Collector](r *Registry, o Opts, c C) (C, error) {
	if err := r.reg.Register(c); err != nil {
		var zero C
		return zero, fmt.Errorf("metrics: register %s: %w", o.Name, err)
	}
	return c, nil
}
