// Package scheduler is the scheduler module: persisted job definitions and the
// durable queue of job runs (SPEC-001 §3.6, §4.5, ADR-004).
//
// A job_run row is both the execution record and the queue entry. A worker
// takes the next queued run of its collector with SELECT … FOR UPDATE SKIP
// LOCKED, holds it under a lease that it renews, and finishes it with a final
// status. A run whose lease passes is returned to the queue until its attempts
// are used up. A cancel request sets cancel_requested_at, which the worker
// sees on its next heartbeat or IsCancelRequested call (SEC-033).
//
// This package holds the types and the rules that apply before anything is
// written: defaults, the check that parameters carry no secrets and the
// redaction and length limit of error text (SEC-024). internal/scheduler/store
// is the PostgreSQL repository. The worker loop and cron evaluation are M2.
package scheduler

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/redact"
)

// Kind is what a job does. The set matches the CHECK of migration 0006.
type Kind string

// The job kinds of SPEC-001 §4.5.
const (
	KindDiscoveryScope        Kind = "discovery.scope"
	KindDiscoveryDevice       Kind = "discovery.device"
	KindPollAvailability      Kind = "poll.availability"
	KindPollInterfaces        Kind = "poll.interfaces"
	KindPollHealth            Kind = "poll.health"
	KindSightingsL2L3         Kind = "sightings.l2l3"
	KindConfigBackup          Kind = "config.backup"
	KindNotifyDeliver         Kind = "notify.deliver"
	KindMaintenanceRetention  Kind = "maintenance.retention"
	KindMaintenanceRollup     Kind = "maintenance.rollup"
	KindMaintenancePartitions Kind = "maintenance.partitions"
	KindReportGenerate        Kind = "report.generate"
)

// Kinds lists every kind, in the order of the specification.
var Kinds = []Kind{
	KindDiscoveryScope, KindDiscoveryDevice, KindPollAvailability, KindPollInterfaces, KindPollHealth,
	KindSightingsL2L3, KindConfigBackup, KindNotifyDeliver, KindMaintenanceRetention, KindMaintenanceRollup,
	KindMaintenancePartitions, KindReportGenerate,
}

// Valid reports whether k is one of Kinds.
func (k Kind) Valid() bool {
	for _, v := range Kinds {
		if k == v {
			return true
		}
	}
	return false
}

// Status is the state of a run.
type Status string

// The run states of SPEC-001 §4.5.
const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
	StatusTimedOut  Status = "timed_out"
)

// Final reports whether s ends a run.
func (s Status) Final() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusCancelled || s == StatusTimedOut
}

// Defaults of SPEC-001 §4.5 and the retention of §3.7.
const (
	DefaultPriority    int16 = 100
	DefaultMaxAttempts int16 = 3
	// MaxErrorLength is the longest error text kept on a run, in characters.
	MaxErrorLength = 4000
	// Retention is how long a finished run is kept.
	Retention = 90 * 24 * time.Hour
)

// Errors returned by the repository.
var (
	ErrNotFound = errors.New("job run not found")
	// ErrDuplicate: a queued or running run already has the same dedupe key.
	ErrDuplicate = errors.New("a run with the same dedupe key is already queued or running")
	// ErrLeaseLost: the run is no longer running under this worker's lease,
	// because the lease passed, the run was returned to the queue or finished.
	ErrLeaseLost = errors.New("job run lease lost")
	// ErrFinished: the run has already ended.
	ErrFinished = errors.New("job run already finished")
	// ErrSecretInParams: parameters must reference credentials by id only.
	ErrSecretInParams = errors.New("job parameters must reference credentials by id, not contain secrets")
	// ErrSiteMismatch: the collector, or the job definition, is not at the
	// run's site (SPEC-001 §3.4).
	ErrSiteMismatch = errors.New("the collector and job definition must belong to the run's site")
)

// Run is one job run.
type Run struct {
	ID                uuid.UUID
	JobID             *uuid.UUID
	SiteID            uuid.UUID
	CollectorID       uuid.UUID
	Kind              Kind
	Status            Status
	Priority          int16
	RunAfter          time.Time
	Attempt           int16
	MaxAttempts       int16
	LeaseOwner        *string
	LeaseExpiresAt    *time.Time
	StartedAt         *time.Time
	FinishedAt        *time.Time
	Params            json.RawMessage
	Progress          json.RawMessage
	Stats             json.RawMessage
	Error             *string
	RequestedBy       *uuid.UUID
	CorrelationID     string
	DedupeKey         *string
	CancelRequestedAt *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// NewRun describes a run to enqueue. Zero values take the defaults.
type NewRun struct {
	JobID       *uuid.UUID
	SiteID      uuid.UUID
	CollectorID uuid.UUID
	Kind        Kind
	// Priority: lower runs first; 0 means DefaultPriority.
	Priority int16
	// RunAfter: zero means now.
	RunAfter time.Time
	// MaxAttempts: 0 means DefaultMaxAttempts.
	MaxAttempts int16
	// Params is a JSON object; nil means {}. It must not contain secrets.
	Params        json.RawMessage
	RequestedBy   *uuid.UUID
	CorrelationID string
	// DedupeKey, when set, allows one queued or running run per key.
	DedupeKey *string
}

// Normalize checks r and fills in the defaults. It returns ErrSecretInParams
// when the parameters contain a secret.
func (r NewRun) Normalize() (NewRun, error) {
	if r.SiteID == uuid.Nil || r.CollectorID == uuid.Nil {
		return r, errors.New("scheduler: run needs a site and a collector")
	}
	if !r.Kind.Valid() {
		return r, fmt.Errorf("scheduler: unknown job kind %q", r.Kind)
	}
	if r.Priority == 0 {
		r.Priority = DefaultPriority
	}
	if r.MaxAttempts == 0 {
		r.MaxAttempts = DefaultMaxAttempts
	}
	if r.MaxAttempts < 1 {
		return r, errors.New("scheduler: max attempts must be at least 1")
	}
	if r.CorrelationID == "" {
		r.CorrelationID = uuid.NewString()
	}
	if len(r.Params) == 0 {
		r.Params = json.RawMessage(`{}`)
	}
	if err := CheckParams(r.Params); err != nil {
		return r, err
	}
	return r, nil
}

// CheckParams returns ErrSecretInParams when params holds a value under a
// secret-looking key or a string that redaction would change, device CLI
// credentials included ("snmpwalk -c x", "enable secret 5 x"), and an error
// when params is not a JSON object. Credential ids ("credential_id") are fine.
func CheckParams(params json.RawMessage) error {
	var v any
	dec := json.NewDecoder(strings.NewReader(string(params)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil || dec.More() {
		return errors.New("scheduler: parameters are not a single JSON value")
	}
	if _, ok := v.(map[string]any); !ok {
		return errors.New("scheduler: parameters must be a JSON object")
	}
	if hasSecret(v, 0) {
		return ErrSecretInParams
	}
	return nil
}

func hasSecret(v any, depth int) bool {
	if depth > 32 {
		return true // fail closed
	}
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			if redact.IsSensitiveKey(k) {
				switch x.(type) {
				case nil, bool:
				default:
					return true
				}
			}
			if hasSecret(x, depth+1) {
				return true
			}
		}
	case []any:
		for _, x := range t {
			if hasSecret(x, depth+1) {
				return true
			}
		}
	case string:
		return redact.String(t) != t || redact.CLI(t) != t
	}
	return false
}

// ErrorText returns the text stored as a run's error: redacted, device CLI
// credentials included, then cut to
// MaxErrorLength characters without splitting a character.
func ErrorText(s string) string {
	s = strings.ToValidUTF8(redact.CLI(redact.String(s)), "\uFFFD")
	if utf8.RuneCountInString(s) <= MaxErrorLength {
		return s
	}
	r := []rune(s)
	return string(r[:MaxErrorLength-1]) + "…"
}
