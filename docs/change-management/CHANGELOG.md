# Changelog

## 2026-12-04 — Delegated approval
Added ADR-020 and AGENT_WORKFLOW §3.1: standing delegation to the coordinating session (autonomy level B).

## 2026-12-04 — M1 second batch (13 of 50 cards)
Merged CARD-M1-07, 08, 12, 16, 18 and 19 and a dependency fix (PRs #72–#77, #79; 2026-12-03/04). Added ADR-019 (owner approvals), added its development dependencies to M1_PLAN §14, corrected CARD-M1-16 and CARD-M1-37 (`settings.changed`; `retention.audit_months` minimum 13) and copied the ADR-018 and review follow-ups into the task cards.

### Added
- Partition manager `internal/platform/partman` (SPEC-001 §3.8, AC-6): creates daily partitions 3 days ahead and monthly partitions 2 months ahead on the `onm_maint` pool, drops expired ones oldest first with an optional `SafeToDrop` veto that runs in the drop transaction (SEC-041), serialises changes with an advisory lock, reports missing partitions (`Check`) and exports `onm_partition_count{parent}` and `onm_partition_drop_total{parent}`.
- Settings service and registry (`internal/platform/settings`): modules register typed keys with a JSON schema and default; the API view (`Get`/`List`/`Set`) hides internal keys; writes record `updated_by`, are reported to an audit sink as `settings.changed` in the transaction of the change (an aborted change is not audited; a failing sink rolls the change back), refresh the in-process cache and notify subscribers (CARD-M1-16, SEC-040).
- Initial settings: `auth.viewer_export` (off), `auth.session.idle_minutes` (30; 5–120), `auth.session.absolute_hours` (12; 1–24), `retention.audit_months` (13; minimum 13 per SPEC-001 §3.7), `telemetry.update_check` (off, SEC-064), and the internal `instance.id`, `setup.completed` and `setup.token_hash`.
- `internal/httpserver` (CARD-M1-18, SEC-016, SEC-017, SEC-018): HTTPS listener (TLS 1.2 or later) with a self-signed ECDSA P-256 certificate generated into the data directory and its SHA-256 fingerprint logged; operator certificates with HSTS; a redirect-only HTTP listener; security headers, correlation id, access log, panic recovery and a 1 MiB body limit with per-route override; static serving of the embedded UI with SPA fallback; graceful shutdown.
- `internal/api/httpx`: RFC 9457 problem writer driven by `x-onm-problem-types` of the embedded contract, with field errors and correlation id (SEC-018).
- Request validation middleware (`openapi3filter`) mapping failures to `invalid-request`, `validation-failed`, `unsupported-media-type`, `payload-too-large`, `precondition-required` and `not-found`; unknown and ambiguously repeated query parameters and duplicate JSON members are refused, as are request bodies with invalid UTF-8 or unpaired surrogate escapes. Response validation can be switched on for tests and CI (SEC-018).
- CSRF check for cookie-authenticated requests: `X-ONM-Request: 1` plus same-origin `Origin`/`Sec-Fetch-Site` (SEC-005).
- Tamper-evident list cursors (HMAC-SHA-256), `limit` parsing, `ETag`/`If-Match` helpers.
- Validation never echoes or logs request values; field pointers of operations with `writeOnly` secrets stop at undeclared names (SEC-023).
- Web scaffold (CARD-M1-08): `web/` project (Vite 7, React 19, TypeScript strict, Vitest) with a placeholder entry point and a committed npm lockfile (SEC-080).
- ESLint rules, applied to every script extension, that forbid raw HTML sinks, `eval`/`new Function` and literal UI text in components, each proven by a fixture (SEC-020).
- Build output check that rejects foreign origins, inline scripts/styles, `data:` URLs and `eval` (SEC-021, SEC-017).
- `web/embed.go`, which embeds `web/dist` into Go, `make/web.mk` and the `ci-web` workflow (check name `web`).
- Supply-chain CI gates (`ci-security.yml`, `make security`): govulncheck and osv-scanner with expiring exceptions (`tools/ci/vuln-exceptions.yaml`), a Go and web dependency licence policy (`tools/licenses/policy.yaml`), gitleaks secret scanning with an optional pre-commit hook, and checks for lockfile sync and SHA-pinned actions with declared permissions (SPEC-004 SEC-080, SEC-082, SEC-085).
- `make lint` now includes the pinned-actions check.
- Gate rules: a vulnerability without a severity rating fails unless excepted; vulnerability exceptions need an approval and expire within 90 days; a tracked `.gitleaksignore`, an error logged by gitleaks or `.gitattributes` cannot switch the secret scan off (probes run in `make security-secrets`).
- Owner approvals (G1, 2026-12-03): `license-checker` 25.0.1 as a development tool; BlueOak-1.0.0 for the development dependencies `minimatch` 11.0.10 and `@isaacs/nonrecursive-glob-match` 1.1.0 only; `@faker-js/faker` GHSA-qxc2-j82w-r537 accepted until 2027-03-02.
- Owner approval (G1, 2026-12-04): one secret-scan allow entry in `.gitleaks.toml`, for the placeholder setup token in `internal/api/httpx/validate_test.go` only (rule `generic-api-key`; both path and value must match).
- Web runtime dependencies `react` and `react-dom` (MIT), and the development dependencies approved in ADR-019.

### Security
- `SECURITY.md` states the supported versions and the private vulnerability reporting path.
- Upgraded indirect Go dependencies with known advisories: `github.com/klauspost/compress` 1.20.1 to 1.20.2 (GO-2026-6865 / GHSA-fpmh-frq8-7rj8), `go.opentelemetry.io/otel`, `otel/metric` and `otel/trace` 1.44.0 to 1.47.0 (GO-2026-6974, GO-2026-6975) and `golang.org/x/crypto` 0.58.0 to 0.59.0 (GO-2026-5932). This adds the indirect module `go.opentelemetry.io/otel/log` 1.47.0 (Apache-2.0); `go mod tidy` also moved the indirect modules `logr`, `x/sync`, `x/sys`, `x/text` and `x/term` (PR #79).
- `tools/apigen` (development tooling, not shipped): `uuid` under `postman-collection` is overridden from 8.3.2 to 11.1.1 (GHSA-w5hq-g745-h8pq).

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
