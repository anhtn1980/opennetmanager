# Changelog

## 2026-12-03 — M1 wave 0 and first wave-1 batch
Merged CARD-M1-01, 02, 04, 05, 09, 10 and 17 (PRs #61, #62, #63, #64, #65, #67, #68, #69). Added ADR-018.

### Added
- Repository skeleton (CARD-M1-01): Go module `github.com/anhtn1980/opennetmanager`, `cmd/onm-server` with a self-registering sub-command registry and a `version` command, `internal/version`, Makefile aggregation contract with `make/core.mk`, `.gitignore`, `.editorconfig`, `sdk/README.md` and `docs/development/REPO_LAYOUT.md`.
- CI for Go (CARD-M1-02): `ci-go.yml` (format, lint, tidy and generated-code drift, race-enabled unit tests, contract tests, `linux/amd64` and `linux/arm64` builds) and `ci-integration.yml` (integration tests on a runner with Docker), with Actions pinned to commit SHAs and read-only permissions (SEC-082); `make/go.mk`, `.golangci.yml`, a pull-request template citing gate and SEC items (SEC-088) and `docs/development/CI.md` listing the required check names.
- In-house migration runner (`internal/platform/db/migrate`): embedded SQL migrations applied under a PostgreSQL advisory lock, ledger `onm.schema_migration`, checksum guard, `-- +migrate Up` / `Down` (dev and test only) / `NoTransaction` markers, out-of-order migrations rejected in production (ADR-017 OQ-M1-05, OQ-M1-08).
- Migration `0001_platform_init`: schema `onm`, extensions `citext`, `btree_gist`, `pg_trgm`, roles `onm_owner`, `onm_app`, `onm_maint`, `onm_readonly` (no login), default privileges (`onm_maint` reads only; retention tables grant it `DELETE` themselves), `PUBLIC` loses temporary tables, `CREATE` on `public` and `EXECUTE` on new functions of `onm_owner`, `onm.uuid_v7()`, table `setting`.
- Connection pools per database role in `internal/platform/db`; the application pool refuses a privileged role, a connection that changes its role after login, members of data or server-file predefined roles and owners of objects in `onm` (SEC-075).
- `onm-server migrate` applies pending migrations and exits. It reads the owner DSN from the server configuration (`ONM_CONFIG`, `ONM_*`), so secret file paths and DSN values never appear in its errors.
- Database test harness `internal/platform/db/testdb` (PostgreSQL 16 by testcontainers-go, or `ONM_TEST_DATABASE_URL`), schema snapshots with `internal/platform/db/schematest` and `tools/schemasnap`, make targets `db-test-integration` and `db-schema-snapshot`.
- Go dependencies `github.com/jackc/pgx/v5`, `github.com/testcontainers/testcontainers-go` and `github.com/google/uuid` (M1_PLAN §14 allow-list).
- OpenAPI toolchain (CARD-M1-05): Redocly and Spectral lint with zero findings and a permission-catalogue check, Go code generated per OpenAPI tag under `internal/api/gen/` (strict server, `Unimplemented` 501 stubs, embedded 3.1 document), TypeScript types in `web/src/api/gen/`, drift and breaking-change checks, a Prism mock, the `ci-api` workflow and Dependabot configuration. See `tools/apigen/README.md`.
- Go dependencies of the generated code: `github.com/getkin/kin-openapi`, `github.com/oapi-codegen/runtime` (both on the M1 allow-list).
- Configuration loader `internal/platform/config` (CARD-M1-09): optional YAML file (`ONM_CONFIG`) overridden by `ONM_*` environment variables, unknown keys rejected, all problems reported at once, redacted dump and a generated key reference in the package README.
- New direct dependency `gopkg.in/yaml.v3` (M1_PLAN §14 allow-list).
- Structured logging and redaction (CARD-M1-10): `internal/logging` (JSON-only `log/slog` logger with `correlation_id`, `request_id` and `component` from the context, `LogPanic` helper), `internal/redact` (key-based and pattern-based redaction: `String`, `Redact`, `RedactJSON`) and the canary-secret test harness `test/canary` for log buffers, HTTP responses and `pg_dump --data-only` output (SEC-044).
- Metrics registry (CARD-M1-17): `internal/platform/metrics` wraps `prometheus/client_golang` with Go runtime, process, `onm_build_info` and HTTP request duration metrics; constructors enforce the `onm_` prefix, the `_total` counter suffix and a label-name allow-list; helper for the SPEC-004 §6 security metrics; `/metrics` handler and server for a separate management listener (default `:9100`, ADR-017).

### Fixed
- CI follow-up (CARD-M1-02): `go-integration` runs `make go-test-integration` (`-count=1`) so results are never replayed from the Go test cache; each job has its own `setup-go` cache key; every push to `main` has its own concurrency group.

### Security
- Database DSNs are accepted as plain values only in `env=dev`; otherwise through `*_FILE` secrets (SEC-075). `ONM_MASTER_KEY` is rejected outside `env=dev` and logs a warning at every start (SEC-013). Telemetry is off by default (SEC-064).

## 2026-12-02 — M1 plan approved
- Merged the M1 plan (`docs/plans/m1/`: 50 task cards, 9 waves, ownership map) (PR #9). Created 28 labels and issues #10–#59 (CARD-M1-01…50).
- Added ADR-017 (OQ-M1-01…18 accepted as recommended).

## 2026-12-02 — M0.5 complete
- Merged SPEC-005 (OpenAPI v0: `api/openapi.yaml`, `api/.spectral.yaml`) (PR #7). Added ADR-016 (SPEC-005 decisions).
- SPEC-001 revision 3: `user_session.step_up_at`, `api_token.last_used_ip`, `job_run.cancel_requested_at`, `discovery_scope.allow_snmp_v2c`/`public_ranges_acknowledged`/`attestation_version`, `identity_operation.reason` and the `api_idempotency` table.
- Updated roadmap, backlog, decision log, status, next actions and handover.

## 2026-12-02 — M0.5 specs approved
- Merged SPEC-001 (data model v2), SPEC-002 (identity reconciliation + fixtures), SPEC-003 (plugin protocol v0: proto + JSON schemas) and SPEC-004 (threat model, SEC-001…090) after cross-review and G1 approval (PRs #2–#5).
- Added ADR-015 (owner decisions A–F); amended ADR-004, ADR-005, ADR-008 and ADR-009; updated PRD §4 retention.
- Added `docs/specs/README.md`; marked `DATABASE_SCHEMA.md` as superseded by SPEC-001.
- Updated roadmap, backlog, decision log, status, next actions and handover.

## 2026-12-02 — Design review and M0.5 plan
- Added design review (`docs/architecture/DESIGN_REVIEW_2026-12.md`) and PRD v0.1 (`docs/product/PRODUCT_REQUIREMENTS.md`).
- Added ADR-001…014 in `docs/change-management/adr/`; accepted target market/scale, Go, PostgreSQL, Postgres job queue, gRPC plugins, React UI, auth/RBAC, Docker Compose, Apache-2.0 and read-only config backup.
- Added agent delivery workflow with approval gates and spec, task-card and report templates.
- Rewrote roadmap (v2, M0.5–M6), backlog, decision log, current status, next actions and handover; deprecated SESSION_SUMMARY.md.
- Accepted ADR-007, ADR-012, ADR-013 and ADR-014; added Apache-2.0 `LICENSE`, `NOTICE` and `.gitattributes`.

## 2026-12-02
- Added project handover checkpoint for owner research and next-session architecture review.
- Marked M0 documentation as complete and M1 implementation as not started.
- Recorded an explicit pause: review scope, architecture and technology choices before creating implementation work.

## Unreleased
- Established OpenNetManager M0 documentation foundation.
- Added agent operating guide, project charter, architecture drafts, logical data model, API draft, plugin/deployment/security principles.
- Added project management, knowledge base, Q&A, development standards and handover templates.

This changelog records repository changes; it does not imply runtime features are implemented.
