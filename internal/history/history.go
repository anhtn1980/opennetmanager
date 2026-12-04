// Package history writes the change history of inventory, identity and topology
// entities, table onm.change_record (SPEC-001 §3.5, §4.16).
//
// A repository records a change through the transaction that makes it, so that
// history cannot drift from state (SPEC-001 §7 AC-10):
//
//	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
//		// ... update the entity through tx ...
//		return recorder.Record(ctx, tx, history.Change{
//			SiteID: site, EntityType: "device", EntityID: id,
//			Op:      history.OpUpdate,
//			Changes: map[string]history.Diff{"os_version": {Old: "17.6.4", New: "17.9.1"}},
//			CauseType: history.CauseObservation, CauseID: &observationID,
//		})
//	})
//
// The caller computes the diff and leaves volatile operational fields
// (oper_status, last_seen, counters) out of it.
//
// # Redaction
//
// Values are redacted before they are stored. A value under a secret-looking
// field name is replaced entirely (nil and booleans are kept), and all other
// values pass through the shared redaction layer, whose limitations apply (see
// package redact). In particular a secret stored under a neutral name, or as a
// {"name": ..., "value": ...} pair, is not recognised.
//
// # Partitions
//
// change_record has no default partition: Record fails, and with it the
// caller's transaction, if the month of the change has none. RegisterPartitions
// hands the table to the partition manager.
package history

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
	"github.com/anhtn1980/opennetmanager/internal/redact"
)

// Table is the partitioned table in schema onm.
const Table = "change_record"

// RetentionMonths is how long change history is kept (SPEC-001 §3.7).
const RetentionMonths = 13

// RegisterPartitions makes m maintain the monthly partitions of the table and
// drop those older than the retention.
func RegisterPartitions(m *partman.Manager) error {
	return m.Register(Table, partman.Monthly, 0, partman.Retention{Months: RetentionMonths}, nil)
}

// Op is what happened to the entity.
type Op string

// The operations of SPEC-001 §4.16.
const (
	OpCreate   Op = "create"
	OpUpdate   Op = "update"
	OpDelete   Op = "delete"
	OpRestore  Op = "restore"
	OpAbsent   Op = "absent"
	OpMerge    Op = "merge"
	OpSplit    Op = "split"
	OpReplace  Op = "replace"
	OpRelocate Op = "relocate"
	OpPromote  Op = "promote"
	OpDemote   Op = "demote"
	OpUndo     Op = "undo"
)

var ops = []Op{
	OpCreate, OpUpdate, OpDelete, OpRestore, OpAbsent, OpMerge,
	OpSplit, OpReplace, OpRelocate, OpPromote, OpDemote, OpUndo,
}

// CauseType is why the change happened.
type CauseType string

// The causes of SPEC-001 §4.16.
const (
	CauseObservation CauseType = "observation"
	CauseUser        CauseType = "user"
	CauseReconciler  CauseType = "reconciler"
	CauseSystem      CauseType = "system"
	CauseRetention   CauseType = "retention"
)

var causeTypes = []CauseType{CauseObservation, CauseUser, CauseReconciler, CauseSystem, CauseRetention}

// Diff is the old and the new value of one field. A value is anything that
// encoding/json can encode; nil stands for no value.
type Diff struct {
	Old, New any
}

// Change is one change of one entity. It becomes exactly one record.
type Change struct {
	SiteID uuid.UUID
	// EntityType is a lower snake_case name such as "device", at most 64 bytes.
	EntityType string
	EntityID   uuid.UUID
	Op         Op
	// Changes is the field-level diff; it may be empty.
	Changes   map[string]Diff
	CauseType CauseType
	// CauseID is the observation, user or identity operation, if there is one.
	CauseID     *uuid.UUID
	JobRunID    *uuid.UUID
	CollectorID *uuid.UUID
	// ChangedAt is the time of the change. Zero means the start time of the
	// transaction by the database clock, which is what repositories want.
	ChangedAt time.Time
}

// Recorder writes change records. The zero value is ready to use.
type Recorder struct {
	secret []func(entityType, field string) bool
}

// Option configures a Recorder.
type Option func(*Recorder)

// WithSecretFields redacts the values of the fields for which match is true, in
// addition to those that redact.IsSensitiveKey recognises. It cannot make a
// secret-looking field readable.
func WithSecretFields(match func(entityType, field string) bool) Option {
	return func(r *Recorder) { r.secret = append(r.secret, match) }
}

// NewRecorder returns a Recorder.
func NewRecorder(opts ...Option) *Recorder {
	r := &Recorder{}
	for _, o := range opts {
		o(r)
	}
	return r
}

const insertSQL = `INSERT INTO onm.change_record
	(id, changed_at, site_id, entity_type, entity_id, op, changes, cause_type, cause_id, job_run_id, collector_id)
VALUES ($1, coalesce($2::timestamptz, now()), $3, $4, $5, $6, $7, $8, $9, $10, $11)`

var entityTypeRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Record writes c through tx, the transaction of the change. It neither commits
// nor rolls back; after an error the caller must roll back.
func (r *Recorder) Record(ctx context.Context, tx pgx.Tx, c Change) error {
	if tx == nil {
		return errors.New("history: a transaction is required")
	}
	if err := c.validate(); err != nil {
		return err
	}
	changes, err := r.encode(c.EntityType, c.Changes)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("history: new id: %w", err)
	}
	var at *time.Time
	if !c.ChangedAt.IsZero() {
		at = &c.ChangedAt
	}
	_, err = tx.Exec(ctx, insertSQL, id, at, c.SiteID, c.EntityType, c.EntityID, string(c.Op),
		changes, string(c.CauseType), c.CauseID, c.JobRunID, c.CollectorID)
	if err != nil {
		return fmt.Errorf("history: record %s of %s %s: %w", c.Op, c.EntityType, c.EntityID, err)
	}
	return nil
}

func (c Change) validate() error {
	switch {
	case c.SiteID == uuid.Nil:
		return errors.New("history: a site id is required")
	case !entityTypeRE.MatchString(c.EntityType):
		return fmt.Errorf("history: invalid entity type %q", c.EntityType)
	case c.EntityID == uuid.Nil:
		return errors.New("history: an entity id is required")
	case !slices.Contains(ops, c.Op):
		return fmt.Errorf("history: unknown operation %q", c.Op)
	case !slices.Contains(causeTypes, c.CauseType):
		return fmt.Errorf("history: unknown cause type %q", c.CauseType)
	}
	return nil
}

// encode returns the redacted diff as {"field": [old, new]}.
func (r *Recorder) encode(entityType string, changes map[string]Diff) (string, error) {
	out := make(map[string][2]any, len(changes))
	for field, d := range changes {
		if field == "" {
			return "", errors.New("history: empty field name")
		}
		secret := r.isSecret(entityType, field)
		var pair [2]any
		for i, v := range [2]any{d.Old, d.New} {
			clean, err := scrub(v, secret)
			if err != nil {
				// The cause is dropped: it can quote the value.
				return "", fmt.Errorf("history: value of field %q cannot be encoded as JSON", field)
			}
			pair[i] = clean
		}
		out[field] = pair
	}
	data, err := json.Marshal(out)
	if err != nil {
		return "", errors.New("history: changes cannot be encoded as JSON")
	}
	return string(data), nil
}

func (r *Recorder) isSecret(entityType, field string) bool {
	return redact.IsSensitiveKey(field) ||
		slices.ContainsFunc(r.secret, func(match func(string, string) bool) bool { return match(entityType, field) })
}

// scrub returns v in its JSON form, redacted. Encoding first makes an
// unencodable value an error instead of a placeholder in the history.
func scrub(v any, secret bool) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var generic any
	if err := d.Decode(&generic); err != nil {
		return nil, err
	}
	if !secret {
		return redact.Redact(generic), nil
	}
	switch generic.(type) {
	case nil, bool:
		return generic, nil
	}
	return redact.Placeholder, nil
}
