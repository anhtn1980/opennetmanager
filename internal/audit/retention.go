package audit

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

// RegisterPartitions configures monthly partitions and the transactional
// retention guard. The caller must ensure partitions exist before appending.
func RegisterPartitions(manager *partman.Manager) error {
	return manager.RegisterWithRetentionSource("audit_record", partman.Monthly, 0, currentRetention, anchor)
}

func currentRetention(ctx context.Context, tx pgx.Tx) (partman.Retention, error) {
	const key = settings.RetentionAuditMonths
	// Same transaction lock as the settings writer, acquired before the audit
	// append lock. A row lock would not protect a setting that has no row yet.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('onm.setting/' || $1::text, 0))`, key); err != nil {
		return partman.Retention{}, err
	}
	var raw []byte
	err := tx.QueryRow(ctx, "SELECT value FROM onm.setting WHERE key = $1", key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return partman.Retention{Months: 13}, nil
	}
	if err != nil {
		return partman.Retention{}, err
	}
	var months int
	if json.Unmarshal(raw, &months) != nil || months < 13 || months > 1200 {
		return partman.Retention{}, errors.New("audit retention setting is invalid")
	}
	return partman.Retention{Months: months}, nil
}

func anchor(ctx context.Context, tx pgx.Tx, part partman.Partition) (bool, error) {
	if err := lockAppend(ctx, tx); err != nil {
		return false, err
	}
	prev, tailTime, err := readTail(ctx, tx)
	if err != nil {
		return false, err
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	if at.Before(tailTime) {
		at = tailTime
	}
	if at.Before(part.To) {
		return false, nil
	}

	action := retentionAction
	var details []byte
	var lastSeq int64
	var lastHash []byte
	err = tx.QueryRow(ctx, `SELECT seq, hash FROM onm.audit_record
		WHERE occurred_at >= $1 AND occurred_at < $2 ORDER BY seq DESC LIMIT 1`, part.From, part.To).
		Scan(&lastSeq, &lastHash)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		action = emptyDropAction
		details, err = json.Marshal(map[string]string{"dropped_partition": part.Name})
	case err == nil:
		if len(lastHash) != 32 {
			return false, errors.New("audit: cannot anchor an invalid hash")
		}
		// The verifier can start from a single anchored boundary. A drop
		// that leaves any earlier chain row would punch a hole after it.
		var earlierSurvives bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM onm.audit_record
			WHERE seq <= $3 AND (occurred_at < $1 OR occurred_at >= $2))`, part.From, part.To, lastSeq).
			Scan(&earlierSurvives); err != nil || earlierSurvives {
			return false, err
		}
		// Anchor the verified chain, preserving evidence if an old record
		// has been edited. The append lock keeps the boundary stable.
		if err := verify(ctx, tx); err != nil {
			return false, err
		}
		details, err = json.Marshal(anchorDetails{Partition: part.Name, LastSeq: lastSeq, LastHash: hex.EncodeToString(lastHash)})
	}
	if err != nil {
		return false, fmt.Errorf("audit: prepare retention record: %w", err)
	}
	if prev == nil {
		prev, err = appendRecord(ctx, tx, at, nil, Record{
			ActorType: "system", Action: genesisAction, Outcome: "success", Details: json.RawMessage("{}"),
		})
		if err != nil {
			return false, err
		}
	}
	_, err = appendRecord(ctx, tx, at, prev, Record{
		ActorType: "system", Action: action, Outcome: "success", Details: details,
	})
	return err == nil, err
}
