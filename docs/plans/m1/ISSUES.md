# M1 issues (machine-readable)

Generated from the card dataset; the card files in `cards/` are the issue bodies. **Do not create issues until the owner approves [M1_PLAN.md](M1_PLAN.md).** `depends-on` lists direct dependencies (full lists are in each card). Branch name: `agent/CARD-M1-NN-<slug>`. Issue title format: `CARD-M1-NN: <title>`.

## Labels to create

| label | description | colour |
|---|---|---|
| `gate:G0` | automatic gate: CI + Reviewer agent | `0e8a16` |
| `gate:G1` | engineer approval required (AGENT_WORKFLOW §3) | `d93f0b` |
| `gate:G2` | owner only (none in M1) | `b60205` |
| `milestone:M1` | M1 walking skeleton | `1d76db` |
| `wave:0` | dependency wave 0 | `5319e7` |
| `wave:1` | dependency wave 1 | `5319e7` |
| `wave:2` | dependency wave 2 | `5319e7` |
| `wave:3` | dependency wave 3 | `5319e7` |
| `wave:4` | dependency wave 4 | `5319e7` |
| `wave:5` | dependency wave 5 | `5319e7` |
| `wave:6` | dependency wave 6 | `5319e7` |
| `wave:7` | dependency wave 7 | `5319e7` |
| `wave:8` | dependency wave 8 | `5319e7` |
| `area:api` | area api | `fbca04` |
| `area:auth` | area auth | `fbca04` |
| `area:ci` | area ci | `fbca04` |
| `area:db` | area db | `fbca04` |
| `area:deploy` | area deploy | `fbca04` |
| `area:docs` | area docs | `fbca04` |
| `area:http` | area http | `fbca04` |
| `area:platform` | area platform | `fbca04` |
| `area:proto` | area proto | `fbca04` |
| `area:security` | area security | `fbca04` |
| `area:test` | area test | `fbca04` |
| `area:web` | area web | `fbca04` |
| `size:S` | estimate ≤ ½ day | `c5def5` |
| `size:M` | estimate ≤ 2 days | `c5def5` |
| `critical-path` | card on the M1 critical path (start first) | `e99695` |

## Cards

| card id | title | labels | gate | wave | est | depends-on | body file |
|---|---|---|---|---|---|---|---|
| CARD-M1-01 | Repository skeleton, Go module and Make contract | gate:G0, milestone:M1, wave:0, area:platform, size:S, critical-path | G0 | 0 | S | - | `cards/CARD-M1-01-repo-skeleton.md` |
| CARD-M1-02 | CI: Go format, lint, unit and integration workflows; PR template | gate:G0, milestone:M1, wave:1, area:ci, size:S | G0 | 1 | S | CARD-M1-01 | `cards/CARD-M1-02-ci-go.md` |
| CARD-M1-03 | Module-boundary lint | gate:G0, milestone:M1, wave:1, area:platform, size:S | G0 | 1 | S | CARD-M1-01 | `cards/CARD-M1-03-modlint.md` |
| CARD-M1-04 | PostgreSQL platform: migration runner, 0001, test harness, schema snapshots | gate:G1, milestone:M1, wave:1, area:db, size:M, critical-path | G1 | 1 | M | CARD-M1-01 | `cards/CARD-M1-04-db-migrate.md` |
| CARD-M1-05 | OpenAPI toolchain: lint, codegen (Go, TS), drift and breaking-change checks, mock | gate:G0, milestone:M1, wave:1, area:api, size:M | G0 | 1 | M | CARD-M1-01 | `cards/CARD-M1-05-api-toolchain.md` |
| CARD-M1-06 | Proto toolchain: buf lint, breaking check, Go codegen | gate:G0, milestone:M1, wave:1, area:proto, size:S | G0 | 1 | S | CARD-M1-01 | `cards/CARD-M1-06-proto-buf.md` |
| CARD-M1-07 | CI: vulnerability, license and secret scans; Actions pinning check | gate:G0, milestone:M1, wave:1, area:ci, size:M | G0 | 1 | M | CARD-M1-01 | `cards/CARD-M1-07-ci-security.md` |
| CARD-M1-08 | Web scaffold: Vite + React + TypeScript, lint rules, CI, Go embed | gate:G0, milestone:M1, wave:1, area:web, size:M | G0 | 1 | M | CARD-M1-01 | `cards/CARD-M1-08-web-scaffold.md` |
| CARD-M1-09 | Configuration loader | gate:G0, milestone:M1, wave:1, area:platform, size:S | G0 | 1 | S | CARD-M1-01 | `cards/CARD-M1-09-config.md` |
| CARD-M1-10 | Structured logging, redaction and canary-secret test harness | gate:G0, milestone:M1, wave:1, area:platform, size:M | G0 | 1 | M | CARD-M1-01 | `cards/CARD-M1-10-logging-redact.md` |
| CARD-M1-11 | Device simulator runtime (SNMP) and CI smoke | gate:G0, milestone:M1, wave:1, area:test, size:M | G0 | 1 | M | CARD-M1-01 | `cards/CARD-M1-11-devsim-runtime.md` |
| CARD-M1-12 | Partition manager | gate:G0, milestone:M1, wave:2, area:db, size:M, critical-path | G0 | 2 | M | CARD-M1-04, CARD-M1-17 | `cards/CARD-M1-12-partman.md` |
| CARD-M1-13 | Sites, locations, collectors: migration 0002, stores and services | gate:G1, milestone:M1, wave:2, area:db, size:S | G1 | 2 | S | CARD-M1-04 | `cards/CARD-M1-13-db-site.md` |
| CARD-M1-14 | Auth tables: migration 0003, role seed, auth store | gate:G1, milestone:M1, wave:3, area:auth, size:M | G1 | 3 | M | CARD-M1-13 | `cards/CARD-M1-14-db-auth.md` |
| CARD-M1-15 | Credential vault: envelope encryption, master-key loader, migration 0005 | gate:G1, milestone:M1, wave:5, area:security, size:M | G1 | 5 | M | CARD-M1-14, CARD-M1-30 | `cards/CARD-M1-15-vault.md` |
| CARD-M1-16 | Settings service and registry | gate:G0, milestone:M1, wave:2, area:platform, size:S | G0 | 2 | S | CARD-M1-04 | `cards/CARD-M1-16-settings.md` |
| CARD-M1-17 | Metrics registry and /metrics endpoint | gate:G0, milestone:M1, wave:1, area:platform, size:S | G0 | 1 | S | CARD-M1-01 | `cards/CARD-M1-17-metrics.md` |
| CARD-M1-18 | HTTP server: TLS bootstrap, headers, body limit, correlation id, SPA serving | gate:G1, milestone:M1, wave:2, area:http, size:M | G1 | 2 | M | CARD-M1-09, CARD-M1-10 | `cards/CARD-M1-18-httpserver.md` |
| CARD-M1-19 | API HTTP helpers: problem writer, request validation, CSRF, cursors, ETag | gate:G1, milestone:M1, wave:2, area:api, size:M | G1 | 2 | M | CARD-M1-05, CARD-M1-10 | `cards/CARD-M1-19-api-httpx.md` |
| CARD-M1-20 | Idempotency store and middleware (migration 0008) | gate:G1, milestone:M1, wave:5, area:api, size:S | G1 | 5 | S | CARD-M1-30 | `cards/CARD-M1-20-api-idempotency.md` |
| CARD-M1-21 | Password hashing and policy (Argon2id) | gate:G1, milestone:M1, wave:1, area:auth, size:S | G1 | 1 | S | CARD-M1-01 | `cards/CARD-M1-21-auth-password.md` |
| CARD-M1-22 | Audit log: migration 0004, hash chain, writer, verify command | gate:G1, milestone:M1, wave:3, area:security, size:M, critical-path | G1 | 3 | M | CARD-M1-10, CARD-M1-12 | `cards/CARD-M1-22-audit.md` |
| CARD-M1-23 | Job queue: migration 0006, enqueue/dequeue/lease/retry, run retention | gate:G1, milestone:M1, wave:4, area:db, size:M | G1 | 4 | M | CARD-M1-14 | `cards/CARD-M1-23-db-jobs.md` |
| CARD-M1-24 | Change history: migration 0007 and history recorder | gate:G1, milestone:M1, wave:3, area:db, size:S | G1 | 3 | S | CARD-M1-12 | `cards/CARD-M1-24-history.md` |
| CARD-M1-25 | Session service and login throttling | gate:G1, milestone:M1, wave:4, area:auth, size:M | G1 | 4 | M | CARD-M1-14, CARD-M1-21, CARD-M1-16 | `cards/CARD-M1-25-auth-session.md` |
| CARD-M1-26 | API token service | gate:G1, milestone:M1, wave:4, area:auth, size:S | G1 | 4 | S | CARD-M1-14 | `cards/CARD-M1-26-auth-token.md` |
| CARD-M1-27 | First-run setup service (one-time setup token) | gate:G1, milestone:M1, wave:4, area:auth, size:S | G1 | 4 | S | CARD-M1-14, CARD-M1-16, CARD-M1-21 | `cards/CARD-M1-27-auth-setup.md` |
| CARD-M1-28 | Authorisation: permission map from the spec, RBAC evaluator, step-up rule | gate:G1, milestone:M1, wave:5, area:auth, size:M | G1 | 5 | M | CARD-M1-14, CARD-M1-30 | `cards/CARD-M1-28-authz.md` |
| CARD-M1-29 | Authentication middleware: cookie sessions and bearer tokens | gate:G1, milestone:M1, wave:5, area:auth, size:M, critical-path | G1 | 5 | M | CARD-M1-25, CARD-M1-26, CARD-M1-30 | `cards/CARD-M1-29-authn.md` |
| CARD-M1-30 | Application wiring: composition root, middleware chain, start-up checks | gate:G1, milestone:M1, wave:4, area:platform, size:M, critical-path | G1 | 4 | M | CARD-M1-08, CARD-M1-16, CARD-M1-18, CARD-M1-19, CARD-M1-22 | `cards/CARD-M1-30-app-wiring.md` |
| CARD-M1-31 | Maintenance loop: partitions, expiry cleanup | gate:G0, milestone:M1, wave:6, area:platform, size:S | G0 | 6 | S | CARD-M1-14, CARD-M1-20 | `cards/CARD-M1-31-maintenance.md` |
| CARD-M1-32 | Handlers: system (health, readiness, system info) | gate:G0, milestone:M1, wave:5, area:api, size:S | G0 | 5 | S | CARD-M1-30 | `cards/CARD-M1-32-h-system.md` |
| CARD-M1-33 | Handlers: first-run setup | gate:G1, milestone:M1, wave:5, area:api, size:S | G1 | 5 | S | CARD-M1-30, CARD-M1-27 | `cards/CARD-M1-33-h-setup.md` |
| CARD-M1-34 | Handlers: login, logout, me, password, step-up, own sessions | gate:G1, milestone:M1, wave:6, area:api, size:M, critical-path | G1 | 6 | M | CARD-M1-29 | `cards/CARD-M1-34-h-auth.md` |
| CARD-M1-35 | Handlers: users, roles and user sessions | gate:G1, milestone:M1, wave:6, area:api, size:M | G1 | 6 | M | CARD-M1-29 | `cards/CARD-M1-35-h-users.md` |
| CARD-M1-36 | Handlers: own and admin API tokens | gate:G1, milestone:M1, wave:6, area:api, size:S | G1 | 6 | S | CARD-M1-29 | `cards/CARD-M1-36-h-tokens.md` |
| CARD-M1-37 | Handlers: settings and audit records (read) | gate:G0, milestone:M1, wave:6, area:api, size:S | G0 | 6 | S | CARD-M1-29 | `cards/CARD-M1-37-h-settings-audit.md` |
| CARD-M1-38 | Handlers: jobs, job runs, sites and locations | gate:G0, milestone:M1, wave:6, area:api, size:M | G0 | 6 | M | CARD-M1-29, CARD-M1-23 | `cards/CARD-M1-38-h-jobs-sites.md` |
| CARD-M1-39 | Contract test: no secret in any response (canary) | gate:G0, milestone:M1, wave:7, area:test, size:S | G0 | 7 | S | CARD-M1-33, CARD-M1-34, CARD-M1-35, CARD-M1-36 | `cards/CARD-M1-39-test-secrets.md` |
| CARD-M1-40 | Contract test: 401, role matrix and step-up over every operation | gate:G1, milestone:M1, wave:7, area:test, size:M, critical-path | G1 | 7 | M | CARD-M1-28, CARD-M1-32, CARD-M1-33, CARD-M1-34, CARD-M1-35, CARD-M1-36, CARD-M1-37, CARD-M1-38 | `cards/CARD-M1-40-test-authz.md` |
| CARD-M1-41 | UI API client wrapper and mock fixtures | gate:G0, milestone:M1, wave:2, area:web, size:M | G0 | 2 | M | CARD-M1-05, CARD-M1-08 | `cards/CARD-M1-41-ui-client.md` |
| CARD-M1-42 | UI shell: routing, layout, i18n (EN/VI), auth guard | gate:G0, milestone:M1, wave:3, area:web, size:M | G0 | 3 | M | CARD-M1-41 | `cards/CARD-M1-42-ui-shell.md` |
| CARD-M1-43 | UI: setup, login, step-up dialog, session expiry | gate:G1, milestone:M1, wave:4, area:web, size:M | G1 | 4 | M | CARD-M1-42 | `cards/CARD-M1-43-ui-auth.md` |
| CARD-M1-44 | UI: empty inventory page and home | gate:G0, milestone:M1, wave:4, area:web, size:S | G0 | 4 | S | CARD-M1-42 | `cards/CARD-M1-44-ui-inventory.md` |
| CARD-M1-45 | Container image: multi-stage build, multi-arch, SBOM, pinned base | gate:G0, milestone:M1, wave:2, area:deploy, size:M | G0 | 2 | M | CARD-M1-07, CARD-M1-08 | `cards/CARD-M1-45-image.md` |
| CARD-M1-46 | Docker Compose reference deployment and secrets bootstrap | gate:G1, milestone:M1, wave:6, area:deploy, size:M | G1 | 6 | M | CARD-M1-15, CARD-M1-32, CARD-M1-45 | `cards/CARD-M1-46-compose.md` |
| CARD-M1-47 | Install guide and backup/restore runbook (draft) with restore smoke test | gate:G0, milestone:M1, wave:7, area:docs, size:M | G0 | 7 | M | CARD-M1-46 | `cards/CARD-M1-47-docs-ops.md` |
| CARD-M1-48 | End-to-end test: compose up → setup → login → empty inventory | gate:G0, milestone:M1, wave:7, area:test, size:M | G0 | 7 | M | CARD-M1-33, CARD-M1-34, CARD-M1-43, CARD-M1-44, CARD-M1-46 | `cards/CARD-M1-48-e2e.md` |
| CARD-M1-49 | Tier-S synthetic fixture generator and fixture lint | gate:G0, milestone:M1, wave:2, area:test, size:M | G0 | 2 | M | CARD-M1-11 | `cards/CARD-M1-49-devsim-fixtures.md` |
| CARD-M1-50 | M1 security evidence and threat-model review | gate:G1, milestone:M1, wave:8, area:docs, size:M, critical-path | G1 | 8 | M | all | `cards/CARD-M1-50-sec-review.md` |

## Same data as JSON

```json
[
 {
  "id": "CARD-M1-01",
  "slug": "repo-skeleton",
  "title": "Repository skeleton, Go module and Make contract",
  "gate": "G0",
  "wave": 0,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:0",
   "area:platform",
   "size:S",
   "critical-path"
  ],
  "depends_on": [],
  "body": "docs/plans/m1/cards/CARD-M1-01-repo-skeleton.md"
 },
 {
  "id": "CARD-M1-02",
  "slug": "ci-go",
  "title": "CI: Go format, lint, unit and integration workflows; PR template",
  "gate": "G0",
  "wave": 1,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:ci",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-02-ci-go.md"
 },
 {
  "id": "CARD-M1-03",
  "slug": "modlint",
  "title": "Module-boundary lint",
  "gate": "G0",
  "wave": 1,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:platform",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-03-modlint.md"
 },
 {
  "id": "CARD-M1-04",
  "slug": "db-migrate",
  "title": "PostgreSQL platform: migration runner, 0001, test harness, schema snapshots",
  "gate": "G1",
  "wave": 1,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:1",
   "area:db",
   "size:M",
   "critical-path"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-04-db-migrate.md"
 },
 {
  "id": "CARD-M1-05",
  "slug": "api-toolchain",
  "title": "OpenAPI toolchain: lint, codegen (Go, TS), drift and breaking-change checks, mock",
  "gate": "G0",
  "wave": 1,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:api",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-05-api-toolchain.md"
 },
 {
  "id": "CARD-M1-06",
  "slug": "proto-buf",
  "title": "Proto toolchain: buf lint, breaking check, Go codegen",
  "gate": "G0",
  "wave": 1,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:proto",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-06-proto-buf.md"
 },
 {
  "id": "CARD-M1-07",
  "slug": "ci-security",
  "title": "CI: vulnerability, license and secret scans; Actions pinning check",
  "gate": "G0",
  "wave": 1,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:ci",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-07-ci-security.md"
 },
 {
  "id": "CARD-M1-08",
  "slug": "web-scaffold",
  "title": "Web scaffold: Vite + React + TypeScript, lint rules, CI, Go embed",
  "gate": "G0",
  "wave": 1,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:web",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-08-web-scaffold.md"
 },
 {
  "id": "CARD-M1-09",
  "slug": "config",
  "title": "Configuration loader",
  "gate": "G0",
  "wave": 1,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:platform",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-09-config.md"
 },
 {
  "id": "CARD-M1-10",
  "slug": "logging-redact",
  "title": "Structured logging, redaction and canary-secret test harness",
  "gate": "G0",
  "wave": 1,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:platform",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-10-logging-redact.md"
 },
 {
  "id": "CARD-M1-11",
  "slug": "devsim-runtime",
  "title": "Device simulator runtime (SNMP) and CI smoke",
  "gate": "G0",
  "wave": 1,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:test",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-11-devsim-runtime.md"
 },
 {
  "id": "CARD-M1-12",
  "slug": "partman",
  "title": "Partition manager",
  "gate": "G0",
  "wave": 2,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:2",
   "area:db",
   "size:M",
   "critical-path"
  ],
  "depends_on": [
   "CARD-M1-04",
   "CARD-M1-17"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-12-partman.md"
 },
 {
  "id": "CARD-M1-13",
  "slug": "db-site",
  "title": "Sites, locations, collectors: migration 0002, stores and services",
  "gate": "G1",
  "wave": 2,
  "estimate": "S",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:2",
   "area:db",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-04"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-13-db-site.md"
 },
 {
  "id": "CARD-M1-14",
  "slug": "db-auth",
  "title": "Auth tables: migration 0003, role seed, auth store",
  "gate": "G1",
  "wave": 3,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:3",
   "area:auth",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-13"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-14-db-auth.md"
 },
 {
  "id": "CARD-M1-15",
  "slug": "vault",
  "title": "Credential vault: envelope encryption, master-key loader, migration 0005",
  "gate": "G1",
  "wave": 5,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:5",
   "area:security",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-14",
   "CARD-M1-30"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-15-vault.md"
 },
 {
  "id": "CARD-M1-16",
  "slug": "settings",
  "title": "Settings service and registry",
  "gate": "G0",
  "wave": 2,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:2",
   "area:platform",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-04"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-16-settings.md"
 },
 {
  "id": "CARD-M1-17",
  "slug": "metrics",
  "title": "Metrics registry and /metrics endpoint",
  "gate": "G0",
  "wave": 1,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:1",
   "area:platform",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-17-metrics.md"
 },
 {
  "id": "CARD-M1-18",
  "slug": "httpserver",
  "title": "HTTP server: TLS bootstrap, headers, body limit, correlation id, SPA serving",
  "gate": "G1",
  "wave": 2,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:2",
   "area:http",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-09",
   "CARD-M1-10"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-18-httpserver.md"
 },
 {
  "id": "CARD-M1-19",
  "slug": "api-httpx",
  "title": "API HTTP helpers: problem writer, request validation, CSRF, cursors, ETag",
  "gate": "G1",
  "wave": 2,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:2",
   "area:api",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-05",
   "CARD-M1-10"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-19-api-httpx.md"
 },
 {
  "id": "CARD-M1-20",
  "slug": "api-idempotency",
  "title": "Idempotency store and middleware (migration 0008)",
  "gate": "G1",
  "wave": 5,
  "estimate": "S",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:5",
   "area:api",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-30"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-20-api-idempotency.md"
 },
 {
  "id": "CARD-M1-21",
  "slug": "auth-password",
  "title": "Password hashing and policy (Argon2id)",
  "gate": "G1",
  "wave": 1,
  "estimate": "S",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:1",
   "area:auth",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-01"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-21-auth-password.md"
 },
 {
  "id": "CARD-M1-22",
  "slug": "audit",
  "title": "Audit log: migration 0004, hash chain, writer, verify command",
  "gate": "G1",
  "wave": 3,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:3",
   "area:security",
   "size:M",
   "critical-path"
  ],
  "depends_on": [
   "CARD-M1-10",
   "CARD-M1-12"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-22-audit.md"
 },
 {
  "id": "CARD-M1-23",
  "slug": "db-jobs",
  "title": "Job queue: migration 0006, enqueue/dequeue/lease/retry, run retention",
  "gate": "G1",
  "wave": 4,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:4",
   "area:db",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-14"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-23-db-jobs.md"
 },
 {
  "id": "CARD-M1-24",
  "slug": "history",
  "title": "Change history: migration 0007 and history recorder",
  "gate": "G1",
  "wave": 3,
  "estimate": "S",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:3",
   "area:db",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-12"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-24-history.md"
 },
 {
  "id": "CARD-M1-25",
  "slug": "auth-session",
  "title": "Session service and login throttling",
  "gate": "G1",
  "wave": 4,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:4",
   "area:auth",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-14",
   "CARD-M1-21",
   "CARD-M1-16"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-25-auth-session.md"
 },
 {
  "id": "CARD-M1-26",
  "slug": "auth-token",
  "title": "API token service",
  "gate": "G1",
  "wave": 4,
  "estimate": "S",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:4",
   "area:auth",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-14"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-26-auth-token.md"
 },
 {
  "id": "CARD-M1-27",
  "slug": "auth-setup",
  "title": "First-run setup service (one-time setup token)",
  "gate": "G1",
  "wave": 4,
  "estimate": "S",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:4",
   "area:auth",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-14",
   "CARD-M1-16",
   "CARD-M1-21"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-27-auth-setup.md"
 },
 {
  "id": "CARD-M1-28",
  "slug": "authz",
  "title": "Authorisation: permission map from the spec, RBAC evaluator, step-up rule",
  "gate": "G1",
  "wave": 5,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:5",
   "area:auth",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-14",
   "CARD-M1-30"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-28-authz.md"
 },
 {
  "id": "CARD-M1-29",
  "slug": "authn",
  "title": "Authentication middleware: cookie sessions and bearer tokens",
  "gate": "G1",
  "wave": 5,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:5",
   "area:auth",
   "size:M",
   "critical-path"
  ],
  "depends_on": [
   "CARD-M1-25",
   "CARD-M1-26",
   "CARD-M1-30"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-29-authn.md"
 },
 {
  "id": "CARD-M1-30",
  "slug": "app-wiring",
  "title": "Application wiring: composition root, middleware chain, start-up checks",
  "gate": "G1",
  "wave": 4,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:4",
   "area:platform",
   "size:M",
   "critical-path"
  ],
  "depends_on": [
   "CARD-M1-08",
   "CARD-M1-16",
   "CARD-M1-18",
   "CARD-M1-19",
   "CARD-M1-22"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-30-app-wiring.md"
 },
 {
  "id": "CARD-M1-31",
  "slug": "maintenance",
  "title": "Maintenance loop: partitions, expiry cleanup",
  "gate": "G0",
  "wave": 6,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:6",
   "area:platform",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-14",
   "CARD-M1-20"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-31-maintenance.md"
 },
 {
  "id": "CARD-M1-32",
  "slug": "h-system",
  "title": "Handlers: system (health, readiness, system info)",
  "gate": "G0",
  "wave": 5,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:5",
   "area:api",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-30"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-32-h-system.md"
 },
 {
  "id": "CARD-M1-33",
  "slug": "h-setup",
  "title": "Handlers: first-run setup",
  "gate": "G1",
  "wave": 5,
  "estimate": "S",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:5",
   "area:api",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-30",
   "CARD-M1-27"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-33-h-setup.md"
 },
 {
  "id": "CARD-M1-34",
  "slug": "h-auth",
  "title": "Handlers: login, logout, me, password, step-up, own sessions",
  "gate": "G1",
  "wave": 6,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:6",
   "area:api",
   "size:M",
   "critical-path"
  ],
  "depends_on": [
   "CARD-M1-29"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-34-h-auth.md"
 },
 {
  "id": "CARD-M1-35",
  "slug": "h-users",
  "title": "Handlers: users, roles and user sessions",
  "gate": "G1",
  "wave": 6,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:6",
   "area:api",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-29"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-35-h-users.md"
 },
 {
  "id": "CARD-M1-36",
  "slug": "h-tokens",
  "title": "Handlers: own and admin API tokens",
  "gate": "G1",
  "wave": 6,
  "estimate": "S",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:6",
   "area:api",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-29"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-36-h-tokens.md"
 },
 {
  "id": "CARD-M1-37",
  "slug": "h-settings-audit",
  "title": "Handlers: settings and audit records (read)",
  "gate": "G0",
  "wave": 6,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:6",
   "area:api",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-29"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-37-h-settings-audit.md"
 },
 {
  "id": "CARD-M1-38",
  "slug": "h-jobs-sites",
  "title": "Handlers: jobs, job runs, sites and locations",
  "gate": "G0",
  "wave": 6,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:6",
   "area:api",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-29",
   "CARD-M1-23"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-38-h-jobs-sites.md"
 },
 {
  "id": "CARD-M1-39",
  "slug": "test-secrets",
  "title": "Contract test: no secret in any response (canary)",
  "gate": "G0",
  "wave": 7,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:7",
   "area:test",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-33",
   "CARD-M1-34",
   "CARD-M1-35",
   "CARD-M1-36"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-39-test-secrets.md"
 },
 {
  "id": "CARD-M1-40",
  "slug": "test-authz",
  "title": "Contract test: 401, role matrix and step-up over every operation",
  "gate": "G1",
  "wave": 7,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:7",
   "area:test",
   "size:M",
   "critical-path"
  ],
  "depends_on": [
   "CARD-M1-28",
   "CARD-M1-32",
   "CARD-M1-33",
   "CARD-M1-34",
   "CARD-M1-35",
   "CARD-M1-36",
   "CARD-M1-37",
   "CARD-M1-38"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-40-test-authz.md"
 },
 {
  "id": "CARD-M1-41",
  "slug": "ui-client",
  "title": "UI API client wrapper and mock fixtures",
  "gate": "G0",
  "wave": 2,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:2",
   "area:web",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-05",
   "CARD-M1-08"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-41-ui-client.md"
 },
 {
  "id": "CARD-M1-42",
  "slug": "ui-shell",
  "title": "UI shell: routing, layout, i18n (EN/VI), auth guard",
  "gate": "G0",
  "wave": 3,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:3",
   "area:web",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-41"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-42-ui-shell.md"
 },
 {
  "id": "CARD-M1-43",
  "slug": "ui-auth",
  "title": "UI: setup, login, step-up dialog, session expiry",
  "gate": "G1",
  "wave": 4,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:4",
   "area:web",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-42"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-43-ui-auth.md"
 },
 {
  "id": "CARD-M1-44",
  "slug": "ui-inventory",
  "title": "UI: empty inventory page and home",
  "gate": "G0",
  "wave": 4,
  "estimate": "S",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:4",
   "area:web",
   "size:S"
  ],
  "depends_on": [
   "CARD-M1-42"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-44-ui-inventory.md"
 },
 {
  "id": "CARD-M1-45",
  "slug": "image",
  "title": "Container image: multi-stage build, multi-arch, SBOM, pinned base",
  "gate": "G0",
  "wave": 2,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:2",
   "area:deploy",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-07",
   "CARD-M1-08"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-45-image.md"
 },
 {
  "id": "CARD-M1-46",
  "slug": "compose",
  "title": "Docker Compose reference deployment and secrets bootstrap",
  "gate": "G1",
  "wave": 6,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:6",
   "area:deploy",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-15",
   "CARD-M1-32",
   "CARD-M1-45"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-46-compose.md"
 },
 {
  "id": "CARD-M1-47",
  "slug": "docs-ops",
  "title": "Install guide and backup/restore runbook (draft) with restore smoke test",
  "gate": "G0",
  "wave": 7,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:7",
   "area:docs",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-46"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-47-docs-ops.md"
 },
 {
  "id": "CARD-M1-48",
  "slug": "e2e",
  "title": "End-to-end test: compose up → setup → login → empty inventory",
  "gate": "G0",
  "wave": 7,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:7",
   "area:test",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-33",
   "CARD-M1-34",
   "CARD-M1-43",
   "CARD-M1-44",
   "CARD-M1-46"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-48-e2e.md"
 },
 {
  "id": "CARD-M1-49",
  "slug": "devsim-fixtures",
  "title": "Tier-S synthetic fixture generator and fixture lint",
  "gate": "G0",
  "wave": 2,
  "estimate": "M",
  "labels": [
   "gate:G0",
   "milestone:M1",
   "wave:2",
   "area:test",
   "size:M"
  ],
  "depends_on": [
   "CARD-M1-11"
  ],
  "body": "docs/plans/m1/cards/CARD-M1-49-devsim-fixtures.md"
 },
 {
  "id": "CARD-M1-50",
  "slug": "sec-review",
  "title": "M1 security evidence and threat-model review",
  "gate": "G1",
  "wave": 8,
  "estimate": "M",
  "labels": [
   "gate:G1",
   "milestone:M1",
   "wave:8",
   "area:docs",
   "size:M",
   "critical-path"
  ],
  "depends_on": "all",
  "body": "docs/plans/m1/cards/CARD-M1-50-sec-review.md"
 }
]
```
