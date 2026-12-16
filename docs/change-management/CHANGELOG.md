# Changelog

## 2026-12-17 — M1 fourth and fifth batches (29 of 50 cards)
Merged CARD-M1-03, 06, 11, 14, 22, 25, 26, 28, 29, 30 and 42, with follow-ups (PRs #88–#116). Added ADR-022 (settings precedence, status still Proposed) and ADR-023 (delegation for all G1 pull requests, superseding ADR-020). This section folds the changelog fragments of those pull requests.

### Added
- Module-boundary lint `tools/modlint` (CARD-M1-03; ADR-002), part of `make lint` through `make/modlint.mk`. Rules R1–R5 with their module, shared-package and database allow-lists in `tools/modlint/rules.yaml`. It reads the non-test and test files of every package of the root module, including files excluded by build constraints.
- Dependency `golang.org/x/tools` v0.52.0 (BSD-3-Clause; M1_PLAN §14, tests/tools), used only by `tools/modlint`; `golang.org/x/mod` v0.42.0 (BSD-3-Clause) as an indirect requirement.
- Proto toolchain for the plugin protocol `onm.plugin.v1` (CARD-M1-06, SPEC-003 P-01): `buf` lint (`STANDARD`, no exceptions), a breaking-change check against the PR base that fails unless the PR is labelled `gate:G1`, and a `proto` CI workflow. Generated Go bindings in `gen/go/onm/plugin/v1`, with a drift check in `make gen-check`.
- Runtime dependencies `google.golang.org/protobuf` (BSD-3-Clause) and `google.golang.org/grpc` (Apache-2.0).
- SNMP device simulator for tests (`tools/devsim`, CARD-M1-11): `snmpsim` in a container serves synthetic fixtures over SNMP v1, v2c and v3, one engine per documentation address, inside isolated Docker networks. `make sim-up`, `make sim-down`, `make sim-validate`; `make sim-smoke` is part of the integration tests (SEC-085). A fixture loader validates `fixture.yaml` against `schemas/simulator-fixture.schema.json` and refuses non-documentation addresses, non-synthetic data, real vendor OIDs and non-test credentials. Three synthetic baseline fixtures (L2 switch, router, access point with hostile strings for SEC-020 tests).
- Migration `0003_auth_init.sql` (CARD-M1-14): `app_user`, `role` (seeded with `viewer`, `operator`, `admin` as in SPEC-005 §3.3), `user_role`, `auth_identity` (unused until M4), `user_session`, `api_token`, and the foreign key `setting.updated_by → app_user`, with schema snapshots. Grants: `onm_readonly` cannot read `password_hash`, `id_hash` or `token_hash`; `onm_app` only reads `role`; `onm_maint` may delete from `user_session`.
- `internal/auth/store`: users with soft delete and login counters, role assignments, sessions, API tokens. Session ids and tokens enter the store only as SHA-256 digests (SEC-004, SEC-006); password hashes must be Argon2id PHC strings (SEC-002).
- Append-only monthly audit records (migration `0004`), a transaction-scoped hash-chain writer, verified retention anchors, and `onm-server audit verify` (CARD-M1-22, SEC-040–042 and SEC-044).
- Server-side session issuance, rotation, revocation and step-up expiry, plus bounded login backoff and a shared password verification limit; failed login and throttle decisions emit audit records and metrics (CARD-M1-25).
- API token service with one-time secret issuance, bounded expiry, scope checks, rate-limited usage tracking and user-scoped revocation (CARD-M1-26).
- Authorization middleware that enforces OpenAPI route permissions, role grants, token scopes, viewer export settings and session step-up (CARD-M1-28).
- Cookie session and bearer authentication middleware backed by the services above; protected routes receive a principal for authorization, and verified bearer requests are marked for CSRF handling (CARD-M1-29).
- Application composition root and `onm-server serve` with a migration-only mode, modular API and lifecycle registrations, and effective settings defaults (CARD-M1-30). Serving requires registered authentication and authorization. Health and readiness run on the public listener; Prometheus metrics run on the management listener.
- Web UI shell (CARD-M1-42): React Router layout (sidebar, top bar), route slots, 404 and error pages, theme tokens with system fonts only (SEC-021); i18next with English and Vietnamese catalogues, a parity test, and a language switch saved through `updateMe.locale` with the browser language as fallback; an auth guard that routes to `/setup`, `/login` or the application from `getSetupStatus` and `getMe` (only problem code `unauthenticated` ends a session; `/login` and `/setup` are placeholders for CARD-M1-43); `<UntrustedText>` for device and network strings (SEC-020); feature modules under `web/src/features/<name>/`.
- Web runtime dependencies `react-router` 7.18.7 and `i18next` 26.7.2 (both MIT).

### Changed
- CARD-M1-03 fixed two imports that broke the new rules, without a rule change or exemption (owner-approved, with an extension of the card's owned paths): `tools/schemasnap` gets its pool from the new `schematest.Open` and no longer imports `pgxpool` (R5); the inventory store integration test uses its own stand-in for the collector module's `SiteUse` (R1).
- CARD-M1-42: `web/src/main.tsx` now mounts the shell, and nothing else. `web/scripts/check-dist.mjs` is weaker by one narrow allowance, in scripts only: the literal `"http://localhost"` with nothing else inside its quotes, and `https://reactrouter.com/en/main/routers/picking-a-router.` only as the end of React Router's "must be used within a data router" message.
- Settings fall back as decided in ADR-022 (#104, #105). `If-Match` is checked after the idempotency lookup (#108). Composition-root and auth-wiring import rules were added to `tools/modlint/rules.yaml` (#109, #113). Login rechecks the credential under the account lock (#111). A generated check covers every OpenAPI route (#115).

### Fixed
- Partition retention values beyond the four-digit calendar range are rejected, and current and future partitions are protected from expiry (CARD-M1-12 follow-up, PR #72 finding 1; #98).
- Partition cleanup re-reads a parent's retention before each candidate drop; an unavailable or invalid policy keeps the partition (CARD-M1-12 follow-up, PR #72 finding 2; #100).

### Security
- Go 1.27.5 is required and the container builder is pinned to its patched image. `golang.org/x/net` is upgraded to v0.64.0 for GO-2026-7051 and GO-2026-7052, with the required `x/crypto` v0.60.0 (#101).
- A dump of `app_user`, `user_session` and `api_token` cannot be taken as `onm_readonly` (CARD-M1-14).

### Known limitations
- Migration `0003` has a lower number than `0007`, already on `main`; a database migrated with `0007` accepts it, `0004` and the later `0005`, `0006` only with `ONM_ENV=dev` or `test` (ADR-021).
- The real inventory/collector pairing (`inventory/store.New` with `collector/store.SiteInUse`) was untested before the composition root; R1 rejects some planned imports of the handler cards, which have needed rule changes (#109, #113).
- The build check cannot tell React Router's bare `"http://localhost"` literal from the same literal in other code; the Content-Security-Policy is the runtime control. A `react-router` upgrade that rewords either allowed string fails the build and needs a new review.

## 2026-12-04 — M1 third batch (18 of 50 cards)
Merged CARD-M1-13, 21, 24, 41 and 45 (PRs #82–#86). Added ADR-021 (owner approvals and the delegated merge) and corrected the status of ADR-020 to Accepted.

### Added
- CARD-M1-45: `onm-server` container image (`deploy/docker/Dockerfile`): web UI and Go server built in stages, linux/amd64 and linux/arm64, `distroless/static` pinned by digest, user `65532:65532`, no shell, writable `/var/lib/onm` (SEC-073, SEC-081).
- CARD-M1-45: `make image`, `image-multiarch`, `image-verify`, `image-sbom`, `image-scan` and the `ci-image` workflow (check name `image`): smoke test, SPDX SBOMs as CI artifacts (SEC-083), Grype and binary govulncheck gated by `tools/ci/vulngate`. Nothing is pushed to a registry.
- Migration `0002`: tables `site`, `location` and `collector`, seeded with site #1 (`default`) and the built-in collector #1 (status `offline` until something reports it online).
- `internal/inventory` with `internal/inventory/store`: list, get, create, update and soft delete of sites and locations, with same-site parents, cycle rejection, computed location paths of at most 600 characters, keyset pages and write preconditions for `If-Match` (row version from `updated_at`).
- `internal/collector` with `internal/collector/store`: read access to collectors and the check that keeps a site with collectors from being deleted.
- `internal/auth/password`: Argon2id password hashing as PHC strings (default
  m=64 MiB, t=3, p=1; settings below m=19 MiB, t=2 are rejected), verification
  with the stored parameters, `NeedsRehash`, and a dummy verification for unknown
  users (SPEC-004 SEC-002, SEC-003).
- Password policy: at least 12 characters, a bundled offline common-password list
  written for this repository (Apache-2.0), and no overlap with the username or
  email address; rejections carry machine-readable reasons for the
  `password-policy` problem.
- Change history (SPEC-001 §4.16): migration `0007` creates `change_record`, partitioned monthly by `changed_at` and owned by `onm_maint` (ADR-018); `onm_app` may insert and read it but not update or delete rows. Package `internal/history` writes one record per change through the caller's transaction (`Recorder.Record`), redacts values under secret-looking field names and registers the table with the partition manager (13-month retention). No production code calls it yet; the M2 inventory cards will.
- `web/src/api/client/`: typed API client over `openapi-fetch` implementing SPEC-005 §3.8
  (CSRF header `X-ONM-Request`, `Idempotency-Key` on every `POST`, `same-origin` credentials,
  `ApiError` parsed from problem+json, JSON Merge Patch media type on `PATCH`, one shared step-up
  prompt for parallel refusals with a single retry per call, redirect following,
  cursor page iterator). Non-2xx answers reject with `ApiError`.
- `web/src/api/mocks/`: synthetic fixtures and an in-process fake API for the M1 operations
  (setup status, login, me, step-up, system info), for tests and local development.
- Web runtime dependency `openapi-fetch` 0.17.0 (MIT; M1_PLAN §14), which brings
  `openapi-typescript-helpers` 0.1.0 (MIT).
- An abort reaches every phase of a call, including the step-up wait, the retry and the body
  download, also in Node after garbage collection (an aborted call sends no password).
- `golang.org/x/crypto` v0.59.0 moves from an indirect to a direct Go dependency (CARD-M1-21; M1_PLAN §14).
- Known limits of the client's abort handling (PR #83 findings 11 and 12): in Node, a `parseAs: 'stream'` caller that drops the response can lose an abort after garbage collection, and an abort while a non-2xx body downloads rejects with `ApiError`, not `AbortError`.

### Security
- SEC-005: the client sends the custom CSRF header on every non-`GET` request.
- SEC-020: server text in `ApiError` is documented as render-as-text-only.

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
