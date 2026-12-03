### Added
- In-house migration runner (`internal/platform/db/migrate`): embedded SQL migrations applied under a PostgreSQL advisory lock, ledger `onm.schema_migration`, checksum guard, `-- +migrate Up` / `Down` (dev and test only) / `NoTransaction` markers, out-of-order migrations rejected in production (ADR-017 OQ-M1-05, OQ-M1-08).
- Migration `0001_platform_init`: schema `onm`, extensions `citext`, `btree_gist`, `pg_trgm`, roles `onm_owner`, `onm_app`, `onm_maint`, `onm_readonly` (no login), default privileges, `onm.uuid_v7()`, table `setting`.
- Connection pools per database role in `internal/platform/db`; the application pool refuses a privileged role (SEC-075).
- `onm-server migrate` applies pending migrations and exits. It reads the owner DSN from the server configuration (`ONM_CONFIG`, `ONM_*`), so secret file paths and DSN values never appear in its errors.
- Database test harness `internal/platform/db/testdb` (PostgreSQL 16 by testcontainers-go, or `ONM_TEST_DATABASE_URL`), schema snapshots with `internal/platform/db/schematest` and `tools/schemasnap`, make targets `db-test-integration` and `db-schema-snapshot`.
- Go dependencies `github.com/jackc/pgx/v5`, `github.com/testcontainers/testcontainers-go` and `github.com/google/uuid` (M1_PLAN §14 allow-list).
