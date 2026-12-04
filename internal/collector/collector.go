// Package collector is the collector module: the processes that produce
// observations (SPEC-001 §4.2, ADR-012). v1 has the built-in collector only;
// enrollment of remote ones follows in M5.
//
// internal/collector/store reads them from PostgreSQL.
package collector

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// BuiltinID is the built-in collector, seeded by migration 0002 in site #1.
var BuiltinID = uuid.MustParse("00000000-0000-7000-8000-000000000002")

// BuiltinNum is the number of the built-in collector.
const BuiltinNum int16 = 1

// ErrNotFound is returned for a collector that does not exist.
var ErrNotFound = errors.New("collector not found")

// Kind tells the built-in collector from remote ones.
type Kind string

// The kinds of SPEC-001 §4.2.
const (
	KindBuiltin Kind = "builtin"
	KindRemote  Kind = "remote"
)

// Status is the state of a collector.
type Status string

// The states of SPEC-001 §4.2.
const (
	StatusPending  Status = "pending"
	StatusOnline   Status = "online"
	StatusOffline  Status = "offline"
	StatusDisabled Status = "disabled"
	StatusRevoked  Status = "revoked"
)

// Collector is one collector.
type Collector struct {
	ID uuid.UUID
	// Num identifies the collector in metric rows and is never reused.
	Num    int16
	SiteID uuid.UUID
	Name   string
	Kind   Kind
	Status Status
	// Version is the build version of the collector.
	Version         *string
	CertFingerprint []byte
	EnrolledAt      *time.Time
	LastSeenAt      *time.Time
	BufferedBacklog *int32
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
