package scheduler

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrJobNotFound is returned for a job definition that does not exist or is
// deleted.
var ErrJobNotFound = errors.New("job not found")

// Job is a job definition (SPEC-001 §4.5). Its parameters and target selector
// are not part of the read model of the API.
type Job struct {
	ID          uuid.UUID
	SiteID      uuid.UUID
	Kind        Kind
	Name        string
	TargetType  *string
	TargetID    *uuid.UUID
	Schedule    *string
	Interval    *time.Duration
	Enabled     bool
	Timeout     time.Duration
	MaxAttempts int16
	CreatedBy   *uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// LastRun is the newest run of the definition, if any.
	LastRun *RunSummary
}

// RunSummary is the short form of a run.
type RunSummary struct {
	ID         uuid.UUID
	Status     Status
	StartedAt  *time.Time
	FinishedAt *time.Time
}

// Sort keys of the lists. The empty key is the default of each list: name for
// job definitions, newest first for runs.
const (
	SortName       = "name"
	SortKind       = "kind"
	SortCreatedAt  = "created_at"
	SortStartedAt  = "started_at"
	SortFinishedAt = "finished_at"
)

// Cursor is the position after the last entry of a page: its sort value, in
// the store's text form, and its id.
type Cursor struct {
	Value string    `json:"v"`
	ID    uuid.UUID `json:"i"`
}

// JobQuery selects job definitions; nil and empty filters match all.
type JobQuery struct {
	SiteID  *uuid.UUID
	Kinds   []Kind
	Enabled *bool
	// Sort is one of SortName, SortKind and SortCreatedAt; Desc reverses it.
	Sort  string
	Desc  bool
	After *Cursor
	// Limit is the number of rows returned; the caller asks for one more than
	// a page to learn whether another follows.
	Limit int
}

// RunQuery selects runs; nil and empty filters match all. Since and Until
// bound the creation time.
type RunQuery struct {
	SiteID   *uuid.UUID
	JobID    *uuid.UUID
	Kinds    []Kind
	Statuses []Status
	Since    *time.Time
	Until    *time.Time
	// Sort is one of SortCreatedAt, SortStartedAt and SortFinishedAt. A run
	// without the time sorts before all others; Desc reverses the order.
	Sort  string
	Desc  bool
	After *Cursor
	Limit int
}
