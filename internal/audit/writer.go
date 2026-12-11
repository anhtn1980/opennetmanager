// Package audit appends and verifies the audit chain (SPEC-001 §4.3).
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/internal/redact"
)

const (
	appendLockKey   int64 = 0x6f6e6d6175646974 // "onmaudit"
	genesisAction         = "audit.genesis"
	retentionAction       = "audit.retention_anchor"
	emptyDropAction       = "audit.retention_drop_empty"
)

// Record is an audit event. Pass details as a structured JSON object with
// descriptive field names so the redactor can remove sensitive values.
type Record struct {
	ActorType     string
	ActorID       *uuid.UUID
	ActorName     string
	Action        string
	TargetType    string
	TargetID      *uuid.UUID
	SiteID        *uuid.UUID
	Outcome       string
	CorrelationID string
	ClientIP      *netip.Addr
	Details       json.RawMessage
}

// Sink is the audit interface for callers that own a database transaction.
type Sink interface {
	WriteTx(context.Context, pgx.Tx, ...Record) error
}

// Writer adds records to the audit chain through the application pool or a
// caller's transaction.
type Writer struct {
	pool *pgxpool.Pool
}

func NewWriter(pool *pgxpool.Pool) *Writer { return &Writer{pool: pool} }

// Write appends a batch in its own transaction.
func (w *Writer) Write(ctx context.Context, records ...Record) error {
	if len(records) == 0 {
		return nil
	}
	if w.pool == nil {
		return errors.New("audit: an application pool is required")
	}
	return pgx.BeginTxFunc(ctx, w.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		return w.WriteTx(ctx, tx, records...)
	})
}

// WriteTx appends a batch in the caller's read-committed transaction. The
// caller must roll back the transaction on error.
func (w *Writer) WriteTx(ctx context.Context, tx pgx.Tx, records ...Record) error {
	if len(records) == 0 {
		return nil
	}
	if tx == nil {
		return errors.New("audit: a transaction is required")
	}
	prepared := make([]Record, len(records))
	for i, record := range records {
		entry, err := prepare(ctx, record)
		if err != nil {
			return fmt.Errorf("audit: record %d: %w", i+1, err)
		}
		prepared[i] = entry
	}
	if err := lockAppend(ctx, tx); err != nil {
		return err
	}
	prev, tailTime, err := readTail(ctx, tx)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	// Keep partition order aligned with sequence order if a clock steps back.
	if now.Before(tailTime) {
		now = tailTime
	}
	if prev == nil {
		prev, err = appendRecord(ctx, tx, now, nil, Record{
			ActorType: "system", Action: genesisAction, Outcome: "success", Details: json.RawMessage("{}"),
		})
		if err != nil {
			return err
		}
	}
	for _, record := range prepared {
		prev, err = appendRecord(ctx, tx, now, prev, record)
		if err != nil {
			return err
		}
	}
	return nil
}

func prepare(ctx context.Context, r Record) (Record, error) {
	if r.Action == "" || r.Action == genesisAction || r.Action == retentionAction || r.Action == emptyDropAction {
		return Record{}, errors.New("invalid or reserved action")
	}
	if len(r.Details) == 0 {
		r.Details = json.RawMessage("{}")
	}
	details, err := redact.RedactJSON(r.Details)
	if err != nil || len(details) == 0 || details[0] != '{' {
		return Record{}, errors.New("details must be a JSON object")
	}
	r.Details = details
	r.ActorName = redact.String(r.ActorName)
	if r.CorrelationID == "" {
		r.CorrelationID = logging.CorrelationID(ctx)
	}
	return r, nil
}

func lockAppend(ctx context.Context, tx pgx.Tx) error {
	var isolation string
	err := tx.QueryRow(ctx, `SELECT current_setting('transaction_isolation'),
		pg_advisory_xact_lock($1)`, appendLockKey).Scan(&isolation, nil)
	if err != nil {
		return fmt.Errorf("audit: acquire append lock: %w", err)
	}
	if isolation != "read committed" && isolation != "read uncommitted" {
		return errors.New("audit: append requires a fresh snapshot after acquiring the lock")
	}
	return nil
}

func readTail(ctx context.Context, tx pgx.Tx) ([]byte, time.Time, error) {
	var hash []byte
	var at time.Time
	err := tx.QueryRow(ctx, `SELECT hash, occurred_at
		FROM onm.audit_record ORDER BY seq DESC LIMIT 1`).Scan(&hash, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("audit: read chain tail: %w", err)
	}
	return hash, at, nil
}

// The canonical array has fixed positions. The timestamp is an integer
// count of UTC microseconds and JSONB supplies the stored representation of
// details. INSERT and verification must use the same expression.
const recordHashSQL = `sha256(coalesce(prev_hash, ''::bytea) || convert_to(jsonb_build_array(
	id, (extract(epoch FROM occurred_at) * 1000000)::bigint, actor_type, actor_id, actor_name,
	action, target_type, target_id, site_id, outcome, correlation_id, client_ip::text, details,
	seq, encode(prev_hash, 'hex'))::text, 'UTF8'))`

const appendSQL = `WITH entry AS (
	SELECT $1::uuid AS id, $2::timestamptz AS occurred_at, $3::text AS actor_type,
		$4::uuid AS actor_id, nullif($5::text, '') AS actor_name, $6::text AS action,
		nullif($7::text, '') AS target_type, $8::uuid AS target_id, $9::uuid AS site_id,
		$10::text AS outcome, nullif($11::text, '') AS correlation_id, $12::inet AS client_ip,
		$13::jsonb AS details, nextval('onm.audit_record_seq') AS seq, $14::bytea AS prev_hash
)
INSERT INTO onm.audit_record (id, occurred_at, actor_type, actor_id, actor_name, action,
	target_type, target_id, site_id, outcome, correlation_id, client_ip, details, seq, prev_hash, hash)
SELECT id, occurred_at, actor_type, actor_id, actor_name, action, target_type, target_id,
	site_id, outcome, correlation_id, client_ip, details, seq, prev_hash, ` + recordHashSQL + `
FROM entry RETURNING hash`

func appendRecord(ctx context.Context, tx pgx.Tx, at time.Time, prev []byte, r Record) ([]byte, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return nil, fmt.Errorf("audit: create record ID: %w", err)
	}
	var hash []byte
	err = tx.QueryRow(ctx, appendSQL, id, at, r.ActorType, r.ActorID, r.ActorName,
		r.Action, r.TargetType, r.TargetID, r.SiteID, r.Outcome, r.CorrelationID, r.ClientIP,
		r.Details, prev).Scan(&hash)
	if err != nil {
		return nil, fmt.Errorf("audit: append record: %w", err)
	}
	return hash, nil
}
