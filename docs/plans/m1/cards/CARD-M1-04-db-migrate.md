# CARD-M1-04: PostgreSQL platform: migration runner, 0001, test harness, schema snapshots

- **Spec:** SPEC-001 §9 CARD-M1-DB-01
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-04-db-migrate`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 1 · **on the critical path**
- **Labels:** `gate:G1` `milestone:M1` `wave:1` `area:db` `size:M` `critical-path`

## Goal
Provide the migration framework (advisory lock, ledger, checksum guard), the platform migration `0001`, the database roles, pooled connections per role and the shared test database harness every DB card uses.

## Owned paths (may modify only these)
- `internal/platform/db/*.go`
- `internal/platform/db/migrate/`
- `internal/platform/db/testdb/`
- `internal/platform/db/schematest/`
- `internal/platform/db/migrations/embed.go`
- `internal/platform/db/migrations/0001_platform_init.sql`
- `internal/platform/db/schema/README.md`
- `internal/platform/db/schema/setting.json`
- `internal/platform/db/schema/schema_migration.json`
- `tools/schemasnap/`
- `cmd/onm-server/cmd_migrate.go`
- `make/db.mk`
- `docs/change-management/unreleased/CARD-M1-04.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §3.2 (conventions), §4.1 (`setting`, `schema_migration`), §4.18 (migration conventions, DB roles), §7 AC-1, AC-2, AC-15, §8
- SPEC-004 SEC-075
- ADR-003

## Acceptance criteria
- [ ] **Runner decision recorded in the PR: in-house runner (recommended, see OQ-M1-05) unless the owner approves `pressly/goose`.** Migrations are embedded (`go:embed *.sql`), applied in version order under `pg_advisory_lock`, ledger `onm.schema_migration (version, name, checksum, applied_at, duration_ms)`.
- [ ] Parses `-- +migrate Up`, optional `-- +migrate Down` (dev/test only) and `-- +migrate NoTransaction` (single-statement files); one transaction per migration otherwise.
- [ ] A changed checksum of an applied migration aborts start-up with a clear error (AC-15). Re-applying on an up-to-date database is a no-op. Gaps in numbering are allowed (cards merge out of order); an applied version higher than a pending one is an error in production mode and allowed with `ONM_ENV=dev|test` (OQ-M1-08).
- [ ] `0001_platform_init.sql`: schema `onm`; extensions listed in SPEC-001 §3.2/§4.1; roles `onm_owner`, `onm_app`, `onm_maint`, `onm_readonly` created `IF NOT EXISTS` as NOLOGIN (login and password are provisioned by deployment, CARD-M1-46); default privileges so `onm_app` gets DML on future tables in `onm` and no DDL; `onm.uuid_v7()`; table `setting`.
- [ ] `internal/platform/db`: three pool constructors (owner for migrations, app for normal work, maint for partition and retention code) with separate DSNs; the server code path never uses owner/maint for requests.
- [ ] `testdb`: starts PostgreSQL 16 (testcontainers-go, image pinned by digest) or uses `ONM_TEST_DATABASE_URL`, applies migrations, returns the three pools, isolates tests (template database or schema reset). `make test-integration` runs `go test -tags integration ./internal/platform/db/...`.
- [ ] `tools/schemasnap` dumps a table's columns, types, nullability, defaults, CHECKs, FKs and indexes to `internal/platform/db/schema/<table>.json`; `schematest` compares the live catalogue to the union of snapshot files and fails on a table without a snapshot (AC-1). Convention: each table's snapshot file is owned by the card that creates the table.
- [ ] Tests: from-empty apply, idempotent re-apply, checksum guard, advisory-lock exclusion with two concurrent runners, `uuid_v7()` round-trip and ordering (AC-2), role grants (`onm_app` cannot CREATE TABLE).
- [ ] `onm-server migrate` sub-command applies pending migrations and exits (`--migrate-only` for `serve` is added by CARD-M1-30).
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-04.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-075

## Out of scope
- Any domain table other than `setting` (each domain card adds its own migration).
- Role passwords and login (CARD-M1-46).
- Partition manager (CARD-M1-12).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
