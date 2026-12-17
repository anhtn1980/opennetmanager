package maintenance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

// MaxClockSkew is the largest difference between the server clock and the
// database clock at which expired partitions are still dropped.
const MaxClockSkew = 5 * time.Minute

// ErrClockSkew is returned when the server clock and the database clock differ
// by more than MaxClockSkew. Partitions are then created but none is dropped:
// a clock far in the future would otherwise drop history that is still in
// retention (PR #72 finding 3).
var ErrClockSkew = errors.New("maintenance: server and database clocks differ; expired partitions were not dropped")

// DatabaseNow reads now() from the database.
type DatabaseNow func(ctx context.Context) (time.Time, error)

// Partitions returns the task that creates missing partitions, refreshes the
// partition gauges and drops expired partitions (SPEC-001 §3.8). The drop is
// skipped when dbNow differs from the server clock by more than MaxClockSkew.
func Partitions(m *partman.Manager, dbNow DatabaseNow) Task {
	return Task{Name: "partitions", Run: func(ctx context.Context, now time.Time) (int64, error) {
		created, err := m.EnsurePartitions(ctx, now)
		rows := int64(len(created))
		if err != nil {
			return rows, err
		}
		db, err := dbNow(ctx)
		if err != nil {
			return rows, fmt.Errorf("read database clock: %w", err)
		}
		if d := db.Sub(now); d > MaxClockSkew || d < -MaxClockSkew {
			return rows, fmt.Errorf("%w (server %s, database %s)", ErrClockSkew, now.UTC().Format(time.RFC3339), db.UTC().Format(time.RFC3339))
		}
		res, err := m.DropExpired(ctx, now)
		return rows + int64(len(res.Dropped)), err
	}}
}

// PoolNow reads the database clock through pool.
func PoolNow(pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) DatabaseNow {
	return func(ctx context.Context) (t time.Time, err error) {
		err = pool.QueryRow(ctx, "SELECT now()").Scan(&t)
		return t, err
	}
}
