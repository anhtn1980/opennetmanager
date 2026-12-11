//go:build integration

package audit

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

// BenchmarkAuditInsert isolates the per-row hash cost in otherwise equivalent
// PostgreSQL inserts. It excludes transaction setup and the shared tail lock.
func BenchmarkAuditInsert(b *testing.B) {
	d := testdb.New(b)
	ctx, cancel := context.WithTimeout(b.Context(), time.Minute)
	defer cancel()
	registry, err := metrics.New()
	if err != nil {
		b.Fatal(err)
	}
	manager, err := partman.New(d.Maint, registry)
	if err != nil {
		b.Fatal(err)
	}
	if err := RegisterPartitions(manager); err != nil {
		b.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := manager.EnsurePartitions(ctx, at); err != nil {
		b.Fatal(err)
	}
	noHash := strings.Replace(appendSQL, recordHashSQL, "decode(repeat('00', 32), 'hex')", 1)
	for _, sample := range []struct {
		name string
		sql  string
	}{{"without_hash", noHash}, {"with_hash", appendSQL}} {
		b.Run(sample.name, func(b *testing.B) {
			tx, err := d.App.Begin(ctx)
			if err != nil {
				b.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			details := []byte(`{"entity":"system","changes":{"before":24,"after":36}}`)
			prev := make([]byte, 32)
			for b.Loop() {
				err := tx.QueryRow(ctx, sample.sql, uuid.New(), at, "system", nil, "",
					"test.event", "", nil, nil, "success", "", nil, details, prev).Scan(&prev)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
