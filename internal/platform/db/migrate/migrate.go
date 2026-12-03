// Package migrate is the in-house migration runner (SPEC-001 §4.18, ADR-017
// OQ-M1-05). Migrations are applied in version order while holding a
// PostgreSQL advisory lock and recorded with a checksum in
// onm.schema_migration.
//
// Markers in a file:
//
//	-- +migrate Up             required; the forward migration
//	-- +migrate Down           optional; used in dev and test only
//	-- +migrate NoTransaction  one statement per section, run outside a transaction
//
// Every other file runs in one transaction together with its ledger row. Once
// the ledger belongs to another role (migration 0001 gives it to onm_owner),
// migrations run as that role, so the objects they create have one owner even
// when a superuser applies them.
package migrate

import (
	"context"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LockKey is the advisory lock held while migrating ("onmmigr" in ASCII).
const LockKey int64 = 0x6f6e6d6d696772

const (
	ledger     = "onm.schema_migration"
	searchPath = "onm, public"
	lockPoll   = 200 * time.Millisecond
)

const createLedger = `
CREATE SCHEMA IF NOT EXISTS onm;
CREATE TABLE onm.schema_migration (
  version     integer PRIMARY KEY,
  name        text NOT NULL,
  checksum    bytea NOT NULL,
  applied_at  timestamptz NOT NULL DEFAULT now(),
  duration_ms integer NOT NULL
);
COMMENT ON TABLE onm.schema_migration IS 'Ledger of applied migrations, written by the migration runner only (SPEC-001 §4.18).';
COMMENT ON COLUMN onm.schema_migration.checksum IS 'SHA-256 of the migration file, read with LF line ends.';
`

// Options configure a run.
type Options struct {
	// Env is "prod" (also the meaning of ""), "dev" or "test". Outside prod,
	// out-of-order and unknown applied versions are accepted and Down works.
	Env string
	// Logf, if set, receives progress messages.
	Logf func(format string, args ...any)
}

func (o Options) logf(format string, args ...any) {
	if o.Logf != nil {
		o.Logf(format, args...)
	}
}

// Up applies every pending migration found in fsys and returns those it
// applied. On an up-to-date database it changes nothing. If another process is
// migrating, Up waits for it until ctx ends. On error the returned slice lists
// the migrations that were committed before the failure.
func Up(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, o Options) ([]Migration, error) {
	files, err := Load(fsys)
	if err != nil {
		return nil, err
	}
	if _, err := relaxed(o.Env); err != nil {
		return nil, err
	}
	var done []Migration
	err = locked(ctx, pool, o, func(c *pgx.Conn) error {
		applied, err := readLedger(ctx, c)
		if err != nil {
			return err
		}
		todo, err := pending(files, applied, o.Env)
		if err != nil {
			return err
		}
		for _, m := range todo {
			start := time.Now()
			err := run(ctx, c, m.NoTransaction, m.Up, func(q execer) error {
				_, err := q.Exec(ctx, "INSERT INTO "+ledger+" (version, name, checksum, duration_ms) VALUES ($1, $2, $3, $4)",
					m.Version, m.Name, m.Checksum, time.Since(start).Milliseconds())
				return err
			})
			if err != nil {
				return fmt.Errorf("apply %s: %w", m, err)
			}
			o.logf("applied %s in %s", m, time.Since(start).Round(time.Millisecond))
			done = append(done, m)
		}
		return nil
	})
	return done, err
}

// Down reverts the newest steps applied migrations, newest first. It is for
// development and tests only.
func Down(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, steps int, o Options) ([]Migration, error) {
	lax, err := relaxed(o.Env)
	if err != nil {
		return nil, err
	}
	if !lax {
		return nil, ErrDownNotAllowed
	}
	files, err := Load(fsys)
	if err != nil {
		return nil, err
	}
	var done []Migration
	err = locked(ctx, pool, o, func(c *pgx.Conn) error {
		applied, err := readLedger(ctx, c)
		if err != nil {
			return err
		}
		// Rejects changed files before anything is reverted.
		if _, err := pending(files, applied, o.Env); err != nil {
			return err
		}
		for i := len(files) - 1; i >= 0 && len(done) < steps; i-- {
			m := files[i]
			if _, ok := applied[m.Version]; !ok {
				continue
			}
			if m.Down == "" {
				return fmt.Errorf("%w: %s", ErrNoDown, m)
			}
			err := run(ctx, c, m.NoTransaction, m.Down, func(q execer) error {
				_, err := q.Exec(ctx, "DELETE FROM "+ledger+" WHERE version = $1", m.Version)
				return err
			})
			if err != nil {
				return fmt.Errorf("revert %s: %w", m, err)
			}
			o.logf("reverted %s", m)
			done = append(done, m)
		}
		return nil
	})
	return done, err
}

// locked runs fn on a dedicated connection that holds the advisory lock and has
// a ledger. The connection is closed afterwards, which releases the lock and
// discards any session state a migration left behind.
func locked(ctx context.Context, pool *pgxpool.Pool, o Options, fn func(*pgx.Conn) error) (err error) {
	pc, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("connect for migration: %w", err)
	}
	c := pc.Hijack()
	defer func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if cerr := c.Close(cctx); cerr != nil && err == nil {
			o.logf("close migration connection: %v", cerr)
		}
	}()
	if err := lock(ctx, c, o); err != nil {
		return err
	}
	if err := ensureLedger(ctx, c); err != nil {
		return fmt.Errorf("create %s: %w", ledger, err)
	}
	return fn(c)
}

// lock polls pg_try_advisory_lock instead of blocking in pg_advisory_lock: a
// blocked statement holds a snapshot, which would deadlock with a
// CREATE INDEX CONCURRENTLY run by the lock holder.
func lock(ctx context.Context, c *pgx.Conn, o Options) error {
	for waiting := false; ; waiting = true {
		var ok bool
		if err := c.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", LockKey).Scan(&ok); err != nil {
			return fmt.Errorf("take migration lock: %w", err)
		}
		if ok {
			return nil
		}
		if !waiting {
			o.logf("waiting for another process to finish migrating")
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for migration lock: %w", ctx.Err())
		case <-time.After(lockPoll):
		}
	}
}

func ensureLedger(ctx context.Context, c *pgx.Conn) error {
	// The catalogue is read directly: CREATE SCHEMA IF NOT EXISTS would need
	// CREATE on the database even when there is nothing to create.
	var exists bool
	err := c.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_tables
		WHERE schemaname = 'onm' AND tablename = 'schema_migration')`).Scan(&exists)
	if err != nil || exists {
		return err
	}
	return pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, createLedger)
		return err
	})
}

func readLedger(ctx context.Context, c *pgx.Conn) (map[int][]byte, error) {
	rows, err := c.Query(ctx, "SELECT version, checksum FROM "+ledger)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ledger, err)
	}
	applied := map[int][]byte{}
	var version int
	var sum []byte
	if _, err := pgx.ForEachRow(rows, []any{&version, &sum}, func() error {
		applied[version] = append([]byte(nil), sum...)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read %s: %w", ledger, err)
	}
	return applied, nil
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// run executes one section and then record, atomically unless noTx. Without
// arguments pgx uses the simple protocol, which accepts several statements.
func run(ctx context.Context, c *pgx.Conn, noTx bool, sql string, record func(execer) error) error {
	// The role to migrate as: the owner of the ledger, if that is not us.
	var owner string
	err := c.QueryRow(ctx, `SELECT CASE WHEN tableowner <> current_user THEN quote_ident(tableowner) ELSE '' END
		FROM pg_catalog.pg_tables WHERE schemaname = 'onm' AND tablename = 'schema_migration'`).Scan(&owner)
	if err != nil {
		return fmt.Errorf("find ledger owner: %w", err)
	}
	prepare := func(q execer, scope string) error {
		if _, err := q.Exec(ctx, "SET "+scope+" search_path = "+searchPath); err != nil {
			return err
		}
		if owner == "" {
			return nil
		}
		_, err := q.Exec(ctx, "SET "+scope+" ROLE "+owner)
		return err
	}

	if noTx {
		if err := prepare(c, "SESSION"); err != nil {
			return err
		}
		if _, err := c.Exec(ctx, sql); err != nil {
			return fmt.Errorf("%w (run without a transaction: remove any partial result, such as an invalid index, before retrying)", err)
		}
		_, err := c.Exec(ctx, "RESET ROLE")
		if err == nil {
			err = record(c)
		}
		if err != nil {
			return fmt.Errorf("the statement succeeded but was not recorded in %s: %w "+
				"(undo its effect before retrying; a retry runs it again, and IF NOT EXISTS would hide an invalid index)", ledger, err)
		}
		return nil
	}

	return pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
		if err := prepare(tx, "LOCAL"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, sql); err != nil {
			return err
		}
		return record(tx)
	})
}
