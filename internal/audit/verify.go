package audit

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
)

var ErrBrokenChain = errors.New("audit hash chain is broken")

type anchorDetails struct {
	Partition string `json:"dropped_partition"`
	LastSeq   int64  `json:"last_seq"`
	LastHash  string `json:"last_hash"`
}

// Verify checks every surviving record using one snapshot and sets the
// audit chain gauge. Database failures leave the gauge unknown.
func Verify(ctx context.Context, pool *pgxpool.Pool, security *metrics.Security) error {
	err := verify(ctx, pool)
	status := metrics.AuditChainUnknown
	switch {
	case err == nil:
		status = metrics.AuditChainOK
	case errors.Is(err, ErrBrokenChain):
		status = metrics.AuditChainBroken
	}
	security.AuditChainStatus.Set(status)
	return err
}

type chainReader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func verify(ctx context.Context, reader chainReader) error {
	rows, err := reader.Query(ctx, `SELECT seq, action, prev_hash, hash, hash = `+recordHashSQL+`,
		CASE WHEN action = 'audit.retention_anchor' THEN details END
		FROM onm.audit_record ORDER BY seq`)
	if err != nil {
		return fmt.Errorf("audit: read chain: %w", err)
	}
	defer rows.Close()

	var firstSeq, lastSeq int64
	var firstLink string
	var lastHash []byte
	var covered bool
	for rows.Next() {
		var seq int64
		var action string
		var prev, hash, details []byte
		var validHash bool
		if err := rows.Scan(&seq, &action, &prev, &hash, &validHash, &details); err != nil {
			return fmt.Errorf("audit: read record: %w", err)
		}
		if seq <= lastSeq || !validHash || len(hash) != 32 {
			return fmt.Errorf("%w at sequence %d: invalid order or record hash", ErrBrokenChain, seq)
		}
		if firstSeq == 0 {
			firstSeq = seq
			if action == genesisAction && prev == nil {
				covered = true
			} else if len(prev) == 32 && action != genesisAction {
				firstLink = hex.EncodeToString(prev)
			} else {
				return fmt.Errorf("%w at sequence %d: invalid chain start", ErrBrokenChain, seq)
			}
		} else if action == genesisAction || !bytes.Equal(prev, lastHash) {
			return fmt.Errorf("%w at sequence %d: invalid previous hash", ErrBrokenChain, seq)
		}
		if action == retentionAction {
			var anchor anchorDetails
			if json.Unmarshal(details, &anchor) != nil || anchor.LastSeq <= 0 ||
				anchor.LastSeq >= seq || len(anchor.LastHash) != 64 || anchor.Partition == "" {
				return fmt.Errorf("%w at sequence %d: invalid retention anchor", ErrBrokenChain, seq)
			}
			if anchor.LastSeq < firstSeq && anchor.LastHash == firstLink {
				covered = true
			}
		}
		lastSeq, lastHash = seq, hash
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("audit: read chain: %w", err)
	}
	if firstSeq != 0 && !covered {
		return fmt.Errorf("%w at sequence %d: missing retention anchor", ErrBrokenChain, firstSeq)
	}
	return nil
}
