# M1 plan — walking skeleton: task cards, waves and ownership

- **Status:** Proposed — awaiting owner review (gate G1 for the plan; cards are G0 or G1 as listed). **No GitHub issues have been created yet.**
- **Author (role):** Planner agent · **Date:** 2026-12-02
- **Inputs:** SPEC-001…005 (approved), ADR-001…016, `api/openapi.yaml` (121 operations, 48 in M1), `proto/onm/plugin/v1`, `docs/development/AGENT_WORKFLOW.md`, ROADMAP M1.
- **Contents of this folder:** this file, 50 card files in [`cards/`](cards/), and [ISSUES.md](ISSUES.md) (issue table and labels).

## 1. Goals and exit criteria

**M1 exit (ROADMAP):** `docker compose up` → log in → see an empty inventory; CI is green; the backup/restore runbook is drafted.

This plan turns that into **50 cards** (20 × S, 30 × M; about 70 agent-days of work in total) that can run in **9 waves**. In practice at most ~6 agents run at once; the waves show what *may* run in parallel, not what must.

What the plan optimises for:
1. **Unblock early.** Wave 1 contains every toolchain and platform card that depends only on the repo skeleton (CI, OpenAPI/proto codegen, migrations framework, web scaffold, config, logging, simulator).
2. **No shared files.** Every path has exactly one owning card (§5). The usual hot spots (Makefile, CI workflows, migrations, schema snapshots, mounts of handlers, CHANGELOG) are split by convention (§2) so that two cards never edit the same file — across all waves, not only within one.
3. **Vertical, testable slices.** Handler cards are tested through the real request chain with `apptest` (CARD-M1-30), long before the UI exists; the UI is developed against the generated types and a mock; the E2E card closes the loop.
4. **Security by construction.** Every M1-tagged SEC item has an implementing card and a test or review (§8). Cards in auth, RBAC, sessions, vault/crypto, TLS, audit or migrations are G1 (SEC-088).

## 2. Conventions that make parallel work safe

These rules are repeated in [`docs/development/REPO_LAYOUT.md`](cards/CARD-M1-01-repo-skeleton.md) (written by CARD-M1-01). Every card file links here.

### 2.1 Shared files
| File | Owner | How other cards avoid editing it |
|---|---|---|
| `go.mod`, `go.sum` | CARD-M1-01 creates them | **Mechanical exception.** Any Go card may change them *only* by running `go mod tidy` as a result of its own imports; on a rebase conflict re-run `go mod tidy`, never hand-merge. CI (`go mod tidy` drift check, CARD-M1-02) enforces it. New direct dependencies must come from the allow-list in §14, otherwise the card is blocked for G1 review. |
| `web/package.json`, `web/package-lock.json` | CARD-M1-08 creates them | Same mechanical rule with `npm install`; UI cards add only allow-listed packages. Node tooling for the API lives in its own `tools/apigen/package.json` (CARD-M1-05). |
| `Makefile` | CARD-M1-01 | Contains only aggregation: `-include make/*.mk`, and targets defined as sums of variables (`LINT_TARGETS`, `TEST_UNIT_TARGETS`, `TEST_CONTRACT_TARGETS`, `INTEGRATION_TARGETS`, `GEN_TARGETS`). Each card adds one fragment `make/<concern>.mk` that it owns. |
| `.github/workflows/*` | one workflow file per concern: `ci-go`, `ci-integration` (02), `ci-api` (05), `ci-proto` (06), `ci-security` (07), `ci-web` (08), `ci-image` (45), `ci-compose` (46), `ci-runbook` (47), `ci-e2e` (48) | Workflows only call `make` targets, so new tests join CI by appending to a Make variable in the card's own fragment. All required workflows run on every PR with no `paths:` filters (otherwise a required check would never report). The list of required check names is kept in `docs/development/CI.md` (02) and applied by the owner (OQ-M1-06). |
| Migrations `internal/platform/db/migrations/` | one file per card; numbers reserved below; `embed.go` (04) embeds `*.sql` so nothing needs an index edit | Numbers (SPEC-001 §4.18, allocated here by the Planner): **0001** CARD-04 · **0002** CARD-13 · **0003** CARD-14 · **0004** CARD-22 · **0005** CARD-15 · **0006** CARD-23 · **0007** CARD-24 · **0008** CARD-20 (idempotency; not in SPEC-001 §9, allocated here) · **0009** reserved for an M1 corrective migration (G1) · **0010+** M2 per SPEC-001 §9. Gaps are legal; the runner tolerates out-of-order merges in dev/test (OQ-M1-08). |
| Schema snapshots | one JSON file per table in `internal/platform/db/schema/<table>.json` | Owned by the card that creates the table; the harness (04) fails on a table without a snapshot. |
| `cmd/onm-server/` | CARD-01 owns `main.go` and `registry.go` | Each command is one file `cmd_<name>.go` that self-registers (`cmd_migrate` 04, `cmd_audit` 22, `cmd_vault` 15, `cmd_serve` 30). |
| `internal/app/` (composition root) | CARD-30 owns `app.go`, `registry.go`, `deps.go`, `apptest/` | Later cards add **their own file** that registers into the registry: `chain_authz.go` (28), `chain_authn.go` (29), `chain_idempotency.go` (20), `startup_vault.go` (15), `background_maintenance.go` (31), `mount_<group>.go` (32–38). |
| Generated code `internal/api/gen/**`, `web/src/api/gen/**`, `gen/**` | CARD-05 / CARD-06 | Never edited by hand; regenerated by `make gen`; CI drift check. |
| Settings keys | `internal/platform/settings/` (16) provides `Register` | Each module registers its keys in its own file. |
| CHANGELOG, `CURRENT_STATUS`, `NEXT_ACTIONS`, `HANDOVER`, ADRs, specs, `api/openapi.yaml`, `proto/` | Reporter / Architect (AGENT_WORKFLOW §4.2) | Cards write one changelog fragment `docs/change-management/unreleased/CARD-M1-NN.md` (a file they own) and put handover notes in the PR. The Reporter folds fragments (OQ-M1-17). |

### 2.2 Other conventions
- **Test layers via Make/Go tags:** unit = plain `go test`; `integration` and `contract` build tags (`make test-integration`, `make test-contract`). Database tests use the shared harness `internal/platform/db/testdb` (CARD-04), PostgreSQL 16.
- **Module boundaries:** checked by `tools/modlint` (CARD-03). Handlers call module root services, never `store` packages. Audit, settings and vault take small consumer-side interfaces (`audit.Sink`, settings reader) so those cards do not depend on each other; the wiring card binds them.
- **Per-tag generated server packages** (CARD-05 delivers; fallback documented there) mean each handler card implements only its own OpenAPI tag; M2 operations answer `501` until their cards land.
- **Branches and PRs:** `agent/CARD-M1-NN-<slug>`, one card = one PR, < 400 changed lines excluding generated code and snapshots. A card that exceeds its estimate is split by the implementer *before* coding further and reported.
- **Blocked → stop and report** (AGENT_WORKFLOW §4.6). In particular, an implementer never edits `api/openapi.yaml`, SPEC-001 or `proto/` to make code fit.
- **Synthetic data only.** Fixtures use RFC 5737/3849 addresses, RFC 7042 MACs, `example.net`, enterprise OID 32473.

## 3. Dependency graph and waves

Thick outline = critical path. Red = G1, green = G0. Edges are the transitive reduction of the direct dependencies (full lists are in the cards).

```mermaid
flowchart LR
  subgraph W0["Wave 0"]
    direction TB
    C01["01 repo-skeleton"]
  end
  subgraph W1["Wave 1"]
    direction TB
    C02["02 ci-go"]
    C03["03 modlint"]
    C04["04 db-migrate"]
    C05["05 api-toolchain"]
    C06["06 proto-buf"]
    C07["07 ci-security"]
    C08["08 web-scaffold"]
    C09["09 config"]
    C10["10 logging-redact"]
    C11["11 devsim-runtime"]
    C17["17 metrics"]
    C21["21 auth-password"]
  end
  subgraph W2["Wave 2"]
    direction TB
    C12["12 partman"]
    C13["13 db-site"]
    C16["16 settings"]
    C18["18 httpserver"]
    C19["19 api-httpx"]
    C41["41 ui-client"]
    C45["45 image"]
    C49["49 devsim-fixtures"]
  end
  subgraph W3["Wave 3"]
    direction TB
    C14["14 db-auth"]
    C22["22 audit"]
    C24["24 history"]
    C42["42 ui-shell"]
  end
  subgraph W4["Wave 4"]
    direction TB
    C23["23 db-jobs"]
    C25["25 auth-session"]
    C26["26 auth-token"]
    C27["27 auth-setup"]
    C30["30 app-wiring"]
    C43["43 ui-auth"]
    C44["44 ui-inventory"]
  end
  subgraph W5["Wave 5"]
    direction TB
    C15["15 vault"]
    C20["20 api-idempotency"]
    C28["28 authz"]
    C29["29 authn"]
    C32["32 h-system"]
    C33["33 h-setup"]
  end
  subgraph W6["Wave 6"]
    direction TB
    C31["31 maintenance"]
    C34["34 h-auth"]
    C35["35 h-users"]
    C36["36 h-tokens"]
    C37["37 h-settings-audit"]
    C38["38 h-jobs-sites"]
    C46["46 compose"]
  end
  subgraph W7["Wave 7"]
    direction TB
    C39["39 test-secrets"]
    C40["40 test-authz"]
    C47["47 docs-ops"]
    C48["48 e2e"]
  end
  subgraph W8["Wave 8"]
    direction TB
    C50["50 sec-review"]
  end
  C01 --> C02
  C01 --> C03
  C01 --> C04
  C01 --> C05
  C01 --> C06
  C01 --> C07
  C01 --> C08
  C01 --> C09
  C01 --> C10
  C01 --> C11
  C04 --> C12
  C17 --> C12
  C04 --> C13
  C13 --> C14
  C14 --> C15
  C30 --> C15
  C04 --> C16
  C01 --> C17
  C09 --> C18
  C10 --> C18
  C05 --> C19
  C10 --> C19
  C30 --> C20
  C01 --> C21
  C10 --> C22
  C12 --> C22
  C14 --> C23
  C12 --> C24
  C14 --> C25
  C21 --> C25
  C16 --> C25
  C14 --> C26
  C14 --> C27
  C16 --> C27
  C21 --> C27
  C14 --> C28
  C30 --> C28
  C25 --> C29
  C26 --> C29
  C30 --> C29
  C08 --> C30
  C16 --> C30
  C18 --> C30
  C19 --> C30
  C22 --> C30
  C14 --> C31
  C20 --> C31
  C30 --> C32
  C30 --> C33
  C27 --> C33
  C29 --> C34
  C29 --> C35
  C29 --> C36
  C29 --> C37
  C29 --> C38
  C23 --> C38
  C33 --> C39
  C34 --> C39
  C35 --> C39
  C36 --> C39
  C28 --> C40
  C32 --> C40
  C33 --> C40
  C34 --> C40
  C35 --> C40
  C36 --> C40
  C37 --> C40
  C38 --> C40
  C05 --> C41
  C08 --> C41
  C41 --> C42
  C42 --> C43
  C42 --> C44
  C07 --> C45
  C08 --> C45
  C15 --> C46
  C32 --> C46
  C45 --> C46
  C46 --> C47
  C33 --> C48
  C34 --> C48
  C43 --> C48
  C44 --> C48
  C46 --> C48
  C11 --> C49
  C02 --> C50
  C03 --> C50
  C06 --> C50
  C24 --> C50
  C31 --> C50
  C39 --> C50
  C40 --> C50
  C47 --> C50
  C48 --> C50
  C49 --> C50
  classDef g1 fill:#fde8e4,stroke:#d93f0b,color:#000
  classDef g0 fill:#e6f4ea,stroke:#0e8a16,color:#000
  classDef cp stroke-width:4px
  class C04,C13,C14,C15,C18,C19,C20,C21,C22,C23,C24,C25,C26,C27,C28,C29,C30,C33,C34,C35,C36,C40,C43,C46,C50 g1
  class C01,C02,C03,C05,C06,C07,C08,C09,C10,C11,C12,C16,C17,C31,C32,C37,C38,C39,C41,C42,C44,C45,C47,C48,C49 g0
  class C01,C04,C12,C22,C30,C29,C34,C40,C50 cp
```

### Wave 0 — 1 card

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-01](cards/CARD-M1-01-repo-skeleton.md) **CP** | Repository skeleton, Go module and Make contract | G0 | S | - | 49 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

### Wave 1 — 12 cards

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-04](cards/CARD-M1-04-db-migrate.md) **CP** | PostgreSQL platform: migration runner, 0001, test harness, schema snapshots | G1 | M | 01 | 29 |
| [CARD-M1-05](cards/CARD-M1-05-api-toolchain.md) | OpenAPI toolchain: lint, codegen (Go, TS), drift and breaking-change checks, mock | G0 | M | 01 | 24 |
| [CARD-M1-08](cards/CARD-M1-08-web-scaffold.md) | Web scaffold: Vite + React + TypeScript, lint rules, CI, Go embed | G0 | M | 01 | 24 |
| [CARD-M1-10](cards/CARD-M1-10-logging-redact.md) | Structured logging, redaction and canary-secret test harness | G0 | M | 01 | 22 |
| [CARD-M1-17](cards/CARD-M1-17-metrics.md) | Metrics registry and /metrics endpoint | G0 | S | 01 | 22 |
| [CARD-M1-09](cards/CARD-M1-09-config.md) | Configuration loader | G0 | S | 01 | 20 |
| [CARD-M1-21](cards/CARD-M1-21-auth-password.md) | Password hashing and policy (Argon2id) | G1 | S | 01 | 13 |
| [CARD-M1-07](cards/CARD-M1-07-ci-security.md) | CI: vulnerability, license and secret scans; Actions pinning check | G0 | M | 01 | 5 |
| [CARD-M1-11](cards/CARD-M1-11-devsim-runtime.md) | Device simulator runtime (SNMP) and CI smoke | G0 | M | 01 | 2 |
| [CARD-M1-02](cards/CARD-M1-02-ci-go.md) | CI: Go format, lint, unit and integration workflows; PR template | G0 | S | 01 | 1 |
| [CARD-M1-03](cards/CARD-M1-03-modlint.md) | Module-boundary lint | G0 | S | 01 | 1 |
| [CARD-M1-06](cards/CARD-M1-06-proto-buf.md) | Proto toolchain: buf lint, breaking check, Go codegen | G0 | S | 01 | 1 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

### Wave 2 — 8 cards

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-12](cards/CARD-M1-12-partman.md) **CP** | Partition manager | G0 | M | 04, 17 | 21 |
| [CARD-M1-13](cards/CARD-M1-13-db-site.md) | Sites, locations, collectors: migration 0002, stores and services | G1 | S | 04 | 21 |
| [CARD-M1-16](cards/CARD-M1-16-settings.md) | Settings service and registry | G0 | S | 04 | 21 |
| [CARD-M1-18](cards/CARD-M1-18-httpserver.md) | HTTP server: TLS bootstrap, headers, body limit, correlation id, SPA serving | G1 | M | 09, 10 | 19 |
| [CARD-M1-19](cards/CARD-M1-19-api-httpx.md) | API HTTP helpers: problem writer, request validation, CSRF, cursors, ETag | G1 | M | 05, 10 | 19 |
| [CARD-M1-41](cards/CARD-M1-41-ui-client.md) | UI API client wrapper and mock fixtures | G0 | M | 05, 08 | 5 |
| [CARD-M1-45](cards/CARD-M1-45-image.md) | Container image: multi-stage build, multi-arch, SBOM, pinned base | G0 | M | 07, 08 | 4 |
| [CARD-M1-49](cards/CARD-M1-49-devsim-fixtures.md) | Tier-S synthetic fixture generator and fixture lint | G0 | M | 11 | 1 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

### Wave 3 — 4 cards

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-22](cards/CARD-M1-22-audit.md) **CP** | Audit log: migration 0004, hash chain, writer, verify command | G1 | M | 10, 12 | 19 |
| [CARD-M1-14](cards/CARD-M1-14-db-auth.md) | Auth tables: migration 0003, role seed, auth store | G1 | M | 13 | 20 |
| [CARD-M1-42](cards/CARD-M1-42-ui-shell.md) | UI shell: routing, layout, i18n (EN/VI), auth guard | G0 | M | 41 | 4 |
| [CARD-M1-24](cards/CARD-M1-24-history.md) | Change history: migration 0007 and history recorder | G1 | S | 12 | 1 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

### Wave 4 — 7 cards

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-30](cards/CARD-M1-30-app-wiring.md) **CP** | Application wiring: composition root, middleware chain, start-up checks | G1 | M | 08, 16, 18, 19, 22 | 18 |
| [CARD-M1-25](cards/CARD-M1-25-auth-session.md) | Session service and login throttling | G1 | M | 14, 21, 16 | 10 |
| [CARD-M1-26](cards/CARD-M1-26-auth-token.md) | API token service | G1 | S | 14 | 10 |
| [CARD-M1-27](cards/CARD-M1-27-auth-setup.md) | First-run setup service (one-time setup token) | G1 | S | 14, 16, 21 | 5 |
| [CARD-M1-23](cards/CARD-M1-23-db-jobs.md) | Job queue: migration 0006, enqueue/dequeue/lease/retry, run retention | G1 | M | 14 | 3 |
| [CARD-M1-43](cards/CARD-M1-43-ui-auth.md) | UI: setup, login, step-up dialog, session expiry | G1 | M | 42 | 2 |
| [CARD-M1-44](cards/CARD-M1-44-ui-inventory.md) | UI: empty inventory page and home | G0 | S | 42 | 2 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

### Wave 5 — 6 cards

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-29](cards/CARD-M1-29-authn.md) **CP** | Authentication middleware: cookie sessions and bearer tokens | G1 | M | 25, 26, 30 | 9 |
| [CARD-M1-32](cards/CARD-M1-32-h-system.md) | Handlers: system (health, readiness, system info) | G0 | S | 30 | 5 |
| [CARD-M1-15](cards/CARD-M1-15-vault.md) | Credential vault: envelope encryption, master-key loader, migration 0005 | G1 | M | 14, 30 | 4 |
| [CARD-M1-33](cards/CARD-M1-33-h-setup.md) | Handlers: first-run setup | G1 | S | 30, 27 | 4 |
| [CARD-M1-20](cards/CARD-M1-20-api-idempotency.md) | Idempotency store and middleware (migration 0008) | G1 | S | 30 | 2 |
| [CARD-M1-28](cards/CARD-M1-28-authz.md) | Authorisation: permission map from the spec, RBAC evaluator, step-up rule | G1 | M | 14, 30 | 2 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

### Wave 6 — 7 cards

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-34](cards/CARD-M1-34-h-auth.md) **CP** | Handlers: login, logout, me, password, step-up, own sessions | G1 | M | 29 | 4 |
| [CARD-M1-35](cards/CARD-M1-35-h-users.md) | Handlers: users, roles and user sessions | G1 | M | 29 | 3 |
| [CARD-M1-36](cards/CARD-M1-36-h-tokens.md) | Handlers: own and admin API tokens | G1 | S | 29 | 3 |
| [CARD-M1-46](cards/CARD-M1-46-compose.md) | Docker Compose reference deployment and secrets bootstrap | G1 | M | 15, 32, 45 | 3 |
| [CARD-M1-37](cards/CARD-M1-37-h-settings-audit.md) | Handlers: settings and audit records (read) | G0 | S | 29 | 2 |
| [CARD-M1-38](cards/CARD-M1-38-h-jobs-sites.md) | Handlers: jobs, job runs, sites and locations | G0 | M | 29, 23 | 2 |
| [CARD-M1-31](cards/CARD-M1-31-maintenance.md) | Maintenance loop: partitions, expiry cleanup | G0 | S | 14, 20 | 1 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

### Wave 7 — 4 cards

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-40](cards/CARD-M1-40-test-authz.md) **CP** | Contract test: 401, role matrix and step-up over every operation | G1 | M | 28, 32, 33, 34, 35, 36, 37, 38 | 1 |
| [CARD-M1-39](cards/CARD-M1-39-test-secrets.md) | Contract test: no secret in any response (canary) | G0 | S | 33, 34, 35, 36 | 1 |
| [CARD-M1-47](cards/CARD-M1-47-docs-ops.md) | Install guide and backup/restore runbook (draft) with restore smoke test | G0 | M | 46 | 1 |
| [CARD-M1-48](cards/CARD-M1-48-e2e.md) | End-to-end test: compose up → setup → login → empty inventory | G0 | M | 33, 34, 43, 44, 46 | 1 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

### Wave 8 — 1 card

| card | title | gate | est | direct deps | unblocks |
|---|---|---|---|---|---|
| [CARD-M1-50](cards/CARD-M1-50-sec-review.md) **CP** | M1 security evidence and threat-model review | G1 | M | all | 0 |

Rows are in suggested start order (critical path first, then by number of cards unblocked).

**Wave sizes:** W0=1, W1=12, W2=8, W3=4, W4=7, W5=6, W6=7, W7=4, W8=1. Wave 1 is intentionally wide; it contains everything that depends only on the skeleton. Start the critical-path cards first (04, 17→12, 10, 09), then the CI and codegen cards so that CI exists as early as possible.

## 4. Critical path

[CARD-M1-01](cards/CARD-M1-01-repo-skeleton.md) (S) → [CARD-M1-04](cards/CARD-M1-04-db-migrate.md) (M) → [CARD-M1-12](cards/CARD-M1-12-partman.md) (M) → [CARD-M1-22](cards/CARD-M1-22-audit.md) (M) → [CARD-M1-30](cards/CARD-M1-30-app-wiring.md) (M) → [CARD-M1-29](cards/CARD-M1-29-authn.md) (M) → [CARD-M1-34](cards/CARD-M1-34-h-auth.md) (M) → [CARD-M1-40](cards/CARD-M1-40-test-authz.md) (M) → [CARD-M1-50](cards/CARD-M1-50-sec-review.md) (M)

Length ≈ **16.5 agent-days** of strictly sequential work (S = 0.5, M = 2) before review latency. 7 of 9 cards on it are G1, so owner turnaround on those PRs dominates the calendar time. Why this path: migrations framework (04) → partition manager (12) → audit (22) → composition root (30, which needs audit, settings, HTTP server and `httpx`) → authentication middleware (29) → login handlers (34) → the router-level authorisation matrix (40) → security evidence (50). A parallel path (04 → 13 → 14 → 25 → 29) joins at 29 and is only 1.5 days shorter. **Mitigations:** keep 12, 22 and 30 as small as the spec allows; review those G1 PRs the same day; 30 provides `apptest` so handler cards do not wait for each other. The UI path (08 → 41 → 42 → 43/44) runs alongside and is not on the critical path; E2E (48) joins both.

Items that could shorten the path if the owner agrees: approve migration-only G1 cards (13, 23, 24) as a batch (OQ-M1-07); accept the audit sink being bound later so 30 no longer waits for 22 (saves about 1.5 days).

## 5. File-ownership map

Every owned path appears exactly once. Directories end with `/`; `*` is a file-name wildcard. **Check performed by the generator that produced these files:** for all 50 cards (228 paths) no two cards own the same path or nested paths — i.e. **0 overlaps overall**, which is stronger than "none within one wave". The only exception is the mechanical `go.mod`/`go.sum`/`web/package*.json` rule in §2.1. Reviewer agents re-run `git diff --name-only` against this map for every PR.

| path | card | wave |
|---|---|---|
| `.dockerignore` | 45 image | 2 |
| `.editorconfig` | 01 repo-skeleton | 0 |
| `.github/dependabot.yml` | 05 api-toolchain | 1 |
| `.github/pull_request_template.md` | 02 ci-go | 1 |
| `.github/workflows/ci-api.yml` | 05 api-toolchain | 1 |
| `.github/workflows/ci-compose.yml` | 46 compose | 6 |
| `.github/workflows/ci-e2e.yml` | 48 e2e | 7 |
| `.github/workflows/ci-go.yml` | 02 ci-go | 1 |
| `.github/workflows/ci-image.yml` | 45 image | 2 |
| `.github/workflows/ci-integration.yml` | 02 ci-go | 1 |
| `.github/workflows/ci-proto.yml` | 06 proto-buf | 1 |
| `.github/workflows/ci-runbook.yml` | 47 docs-ops | 7 |
| `.github/workflows/ci-security.yml` | 07 ci-security | 1 |
| `.github/workflows/ci-web.yml` | 08 web-scaffold | 1 |
| `.gitignore` | 01 repo-skeleton | 0 |
| `.gitleaks.toml` | 07 ci-security | 1 |
| `.golangci.yml` | 02 ci-go | 1 |
| `.pre-commit-config.yaml` | 07 ci-security | 1 |
| `api/redocly.yaml` | 05 api-toolchain | 1 |
| `buf.gen.yaml` | 06 proto-buf | 1 |
| `buf.yaml` | 06 proto-buf | 1 |
| `cmd/onm-server/cmd_audit.go` | 22 audit | 3 |
| `cmd/onm-server/cmd_migrate.go` | 04 db-migrate | 1 |
| `cmd/onm-server/cmd_serve.go` | 30 app-wiring | 4 |
| `cmd/onm-server/cmd_vault.go` | 15 vault | 5 |
| `cmd/onm-server/cmd_version.go` | 01 repo-skeleton | 0 |
| `cmd/onm-server/main.go` | 01 repo-skeleton | 0 |
| `cmd/onm-server/registry.go` | 01 repo-skeleton | 0 |
| `deploy/compose/` | 46 compose | 6 |
| `deploy/docker/` | 45 image | 2 |
| `deploy/test/` | 47 docs-ops | 7 |
| `docs/development/CI.md` | 02 ci-go | 1 |
| `docs/development/REPO_LAYOUT.md` | 01 repo-skeleton | 0 |
| `docs/guides/INSTALL.md` | 47 docs-ops | 7 |
| `docs/runbooks/BACKUP_RESTORE.md` | 47 docs-ops | 7 |
| `docs/runbooks/MASTER_KEY.md` | 47 docs-ops | 7 |
| `docs/security/M1_SEC_EVIDENCE.md` | 50 sec-review | 8 |
| `gen/` | 06 proto-buf | 1 |
| `go.mod` | 01 repo-skeleton | 0 |
| `go.sum` | 01 repo-skeleton | 0 |
| `internal/api/authn/` | 29 authn | 5 |
| `internal/api/gen/` | 05 api-toolchain | 1 |
| `internal/api/handlers/audit/` | 37 h-settings-audit | 6 |
| `internal/api/handlers/auth/` | 34 h-auth | 6 |
| `internal/api/handlers/jobs/` | 38 h-jobs-sites | 6 |
| `internal/api/handlers/settings/` | 37 h-settings-audit | 6 |
| `internal/api/handlers/setup/` | 33 h-setup | 5 |
| `internal/api/handlers/sites/` | 38 h-jobs-sites | 6 |
| `internal/api/handlers/system/` | 32 h-system | 5 |
| `internal/api/handlers/tokens/` | 36 h-tokens | 6 |
| `internal/api/handlers/users/` | 35 h-users | 6 |
| `internal/api/httpx/` | 19 api-httpx | 2 |
| `internal/api/idempotency/` | 20 api-idempotency | 5 |
| `internal/app/app.go` | 30 app-wiring | 4 |
| `internal/app/apptest/` | 30 app-wiring | 4 |
| `internal/app/background_maintenance.go` | 31 maintenance | 6 |
| `internal/app/chain_authn.go` | 29 authn | 5 |
| `internal/app/chain_authz.go` | 28 authz | 5 |
| `internal/app/chain_idempotency.go` | 20 api-idempotency | 5 |
| `internal/app/deps.go` | 30 app-wiring | 4 |
| `internal/app/mount_audit.go` | 37 h-settings-audit | 6 |
| `internal/app/mount_auth.go` | 34 h-auth | 6 |
| `internal/app/mount_jobs.go` | 38 h-jobs-sites | 6 |
| `internal/app/mount_settings.go` | 37 h-settings-audit | 6 |
| `internal/app/mount_setup.go` | 33 h-setup | 5 |
| `internal/app/mount_sites.go` | 38 h-jobs-sites | 6 |
| `internal/app/mount_system.go` | 32 h-system | 5 |
| `internal/app/mount_tokens.go` | 36 h-tokens | 6 |
| `internal/app/mount_users.go` | 35 h-users | 6 |
| `internal/app/registry.go` | 30 app-wiring | 4 |
| `internal/app/startup_vault.go` | 15 vault | 5 |
| `internal/audit/` | 22 audit | 3 |
| `internal/auth/password/` | 21 auth-password | 1 |
| `internal/auth/session/` | 25 auth-session | 4 |
| `internal/auth/setup/` | 27 auth-setup | 4 |
| `internal/auth/store/` | 14 db-auth | 3 |
| `internal/auth/throttle/` | 25 auth-session | 4 |
| `internal/auth/token/` | 26 auth-token | 4 |
| `internal/authz/` | 28 authz | 5 |
| `internal/collector/` | 13 db-site | 2 |
| `internal/history/` | 24 history | 3 |
| `internal/httpserver/` | 18 httpserver | 2 |
| `internal/inventory/site*.go` | 13 db-site | 2 |
| `internal/inventory/store/site*.go` | 13 db-site | 2 |
| `internal/logging/` | 10 logging-redact | 1 |
| `internal/platform/config/` | 09 config | 1 |
| `internal/platform/db/*.go` | 04 db-migrate | 1 |
| `internal/platform/db/migrate/` | 04 db-migrate | 1 |
| `internal/platform/db/migrations/0001_platform_init.sql` | 04 db-migrate | 1 |
| `internal/platform/db/migrations/0002_inventory_sites.sql` | 13 db-site | 2 |
| `internal/platform/db/migrations/0003_auth_init.sql` | 14 db-auth | 3 |
| `internal/platform/db/migrations/0004_audit_init.sql` | 22 audit | 3 |
| `internal/platform/db/migrations/0005_vault_init.sql` | 15 vault | 5 |
| `internal/platform/db/migrations/0006_scheduler_jobs.sql` | 23 db-jobs | 4 |
| `internal/platform/db/migrations/0007_history_change_record.sql` | 24 history | 3 |
| `internal/platform/db/migrations/0008_api_idempotency.sql` | 20 api-idempotency | 5 |
| `internal/platform/db/migrations/embed.go` | 04 db-migrate | 1 |
| `internal/platform/db/schema/api_idempotency.json` | 20 api-idempotency | 5 |
| `internal/platform/db/schema/api_token.json` | 14 db-auth | 3 |
| `internal/platform/db/schema/app_user.json` | 14 db-auth | 3 |
| `internal/platform/db/schema/audit_record.json` | 22 audit | 3 |
| `internal/platform/db/schema/auth_identity.json` | 14 db-auth | 3 |
| `internal/platform/db/schema/change_record.json` | 24 history | 3 |
| `internal/platform/db/schema/collector.json` | 13 db-site | 2 |
| `internal/platform/db/schema/job_run.json` | 23 db-jobs | 4 |
| `internal/platform/db/schema/job.json` | 23 db-jobs | 4 |
| `internal/platform/db/schema/location.json` | 13 db-site | 2 |
| `internal/platform/db/schema/README.md` | 04 db-migrate | 1 |
| `internal/platform/db/schema/role.json` | 14 db-auth | 3 |
| `internal/platform/db/schema/schema_migration.json` | 04 db-migrate | 1 |
| `internal/platform/db/schema/setting.json` | 04 db-migrate | 1 |
| `internal/platform/db/schema/site.json` | 13 db-site | 2 |
| `internal/platform/db/schema/user_role.json` | 14 db-auth | 3 |
| `internal/platform/db/schema/user_session.json` | 14 db-auth | 3 |
| `internal/platform/db/schema/vault_entry.json` | 15 vault | 5 |
| `internal/platform/db/schematest/` | 04 db-migrate | 1 |
| `internal/platform/db/testdb/` | 04 db-migrate | 1 |
| `internal/platform/maintenance/` | 31 maintenance | 6 |
| `internal/platform/metrics/` | 17 metrics | 1 |
| `internal/platform/partman/` | 12 partman | 2 |
| `internal/platform/settings/` | 16 settings | 2 |
| `internal/redact/` | 10 logging-redact | 1 |
| `internal/scheduler/` | 23 db-jobs | 4 |
| `internal/vault/` | 15 vault | 5 |
| `internal/version/` | 01 repo-skeleton | 0 |
| `make/api.mk` | 05 api-toolchain | 1 |
| `make/compose.mk` | 46 compose | 6 |
| `make/core.mk` | 01 repo-skeleton | 0 |
| `make/db.mk` | 04 db-migrate | 1 |
| `make/e2e.mk` | 48 e2e | 7 |
| `make/go.mk` | 02 ci-go | 1 |
| `make/image.mk` | 45 image | 2 |
| `make/modlint.mk` | 03 modlint | 1 |
| `make/proto.mk` | 06 proto-buf | 1 |
| `make/runbook.mk` | 47 docs-ops | 7 |
| `make/security.mk` | 07 ci-security | 1 |
| `make/sim-fixtures.mk` | 49 devsim-fixtures | 2 |
| `make/sim.mk` | 11 devsim-runtime | 1 |
| `make/web.mk` | 08 web-scaffold | 1 |
| `Makefile` | 01 repo-skeleton | 0 |
| `sdk/README.md` | 01 repo-skeleton | 0 |
| `SECURITY.md` | 07 ci-security | 1 |
| `test/canary/` | 10 logging-redact | 1 |
| `test/contract/authz/` | 40 test-authz | 7 |
| `test/contract/secrets/` | 39 test-secrets | 7 |
| `test/e2e/` | 48 e2e | 7 |
| `testdata/fixtures/` | 49 devsim-fixtures | 2 |
| `tools/apigen/` | 05 api-toolchain | 1 |
| `tools/ci/` | 07 ci-security | 1 |
| `tools/devsim-gen/` | 49 devsim-fixtures | 2 |
| `tools/devsim/` | 11 devsim-runtime | 1 |
| `tools/fixturelint/` | 49 devsim-fixtures | 2 |
| `tools/licenses/` | 07 ci-security | 1 |
| `tools/modlint/` | 03 modlint | 1 |
| `tools/schemasnap/` | 04 db-migrate | 1 |
| `web/dist/.gitkeep` | 08 web-scaffold | 1 |
| `web/embed.go` | 08 web-scaffold | 1 |
| `web/eslint.config.js` | 08 web-scaffold | 1 |
| `web/index.html` | 08 web-scaffold | 1 |
| `web/package-lock.json` | 08 web-scaffold | 1 |
| `web/package.json` | 08 web-scaffold | 1 |
| `web/public/` | 42 ui-shell | 3 |
| `web/scripts/` | 08 web-scaffold | 1 |
| `web/src/api/client/` | 41 ui-client | 2 |
| `web/src/api/gen/` | 05 api-toolchain | 1 |
| `web/src/api/mocks/` | 41 ui-client | 2 |
| `web/src/app/` | 42 ui-shell | 3 |
| `web/src/components/` | 42 ui-shell | 3 |
| `web/src/features/auth/` | 43 ui-auth | 4 |
| `web/src/features/home/` | 44 ui-inventory | 4 |
| `web/src/features/inventory/` | 44 ui-inventory | 4 |
| `web/src/i18n/` | 42 ui-shell | 3 |
| `web/src/main.tsx` | 08 web-scaffold | 1 |
| `web/src/routes/` | 42 ui-shell | 3 |
| `web/src/vite-env.d.ts` | 08 web-scaffold | 1 |
| `web/tsconfig.json` | 08 web-scaffold | 1 |
| `web/vite.config.ts` | 08 web-scaffold | 1 |
| `web/vitest.config.ts` | 08 web-scaffold | 1 |
| `docs/change-management/unreleased/CARD-M1-NN.md` | the card with the same NN (50 files, one per card) | — |

## 6. Cards per gate

| Gate | Count | Cards |
|---|---|---|
| **G0** (CI + Reviewer) | 25 | 01, 02, 03, 05, 06, 07, 08, 09, 10, 11, 12, 16, 17, 31, 32, 37, 38, 39, 41, 42, 44, 45, 47, 48, 49 |
| **G1** (owner approval; auth, RBAC, sessions, vault/crypto, TLS, audit, DB migrations, compose hardening, security evidence) | 25 | 04, 13, 14, 15, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 33, 34, 35, 36, 40, 43, 46, 50 |
| **G2** (owner only) | 0 | none — no releases, tags, licence changes or write capabilities in M1. Owner-only repository settings are listed in §15. |

The G1 load is high (25 PRs). Migration cards copy the approved SPEC-001 tables verbatim, so the review is a diff against the spec; see OQ-M1-07 for batching.

## 7. Quality gates and the card that introduces each

| Gate (AGENT_WORKFLOW §5, M1 scope) | Card |
|---|---|
| Go format, lint, vet, tidy check, unit tests (race), cross-compile | 02 |
| PR template with gate and SEC citation (SEC-088); required-checks list | 02 |
| Integration tests against PostgreSQL 16 (CI workflow) | 02 (workflow), 04 (harness) |
| Module-boundary lint | 03 |
| OpenAPI lint (Redocly + Spectral), catalogue equality, codegen drift check, `oasdiff` breaking check, Prism smoke | 05 |
| Proto lint and breaking check (`buf`), codegen drift | 06 |
| Vulnerability scan (`govulncheck`, OSV), licence scan, secret scan (gitleaks), Actions SHA-pinning check, lockfile check | 07 |
| Web: type check, ESLint incl. untrusted-text rule, Vitest, build, no external origins | 08 |
| Schema snapshot test, migration checksum guard | 04 |
| SNMP simulator smoke; tier-S fixtures; fixture sanitisation lint | 11, 49 |
| Secret canary and log-redaction tests | 10 (harness), 39 (all responses), 15 (database dump) |
| Role-matrix, 401 and step-up contract tests | 40 |
| Multi-arch image build (amd64 + arm64), SBOM, image scan | 45 |
| Compose hardening assertions, health/readiness | 46 |
| Backup/restore runbook smoke test | 47 |
| End-to-end: compose up → setup → login → empty inventory | 48 |
| Not yet in M1: fuzz tests (M2, SEC-037), response-time and load tests (M2/M3), signing and provenance (M5) | — |

## 8. SEC-xxx coverage (M1-tagged items from SPEC-004 §5.14)

"Cards" = cards that implement the control or its test; the owning feature card also cites it in its PR (SEC-088).

| SEC | Requirement (short) | Cards | Verify |
|---|---|---|---|
| SEC-001 | Default-deny auth on every route except health, login, setup, static UI | 17, 28, 29, 30, 32, 40 | T |
| SEC-002 | Argon2id hashing, min length 12, offline common-password list, params per hash | 14, 21, 34 | T |
| SEC-003 | Login throttling per account and IP, generic errors, failures audited | 25, 34, 43 | T |
| SEC-004 | Session cookie rules, server-side store, rotation, timeouts, list/revoke | 14, 25, 29, 34, 43, 48 | T |
| SEC-005 | CSRF protection on state-changing requests | 19, 29, 41, 48 | T |
| SEC-006 | API tokens: 256-bit, hashed, shown once, expiry <= 365 d, scoped | 14, 26, 29, 36 | T |
| SEC-007 | No default credentials; one-time setup token; setup disabled afterwards | 27, 33 | T |
| SEC-010 | RBAC from OpenAPI permissions; CI fails without permission; role-matrix test | 05, 28, 35, 40 | T |
| SEC-011 | Step-up re-authentication for sensitive operations (password in M1) | 25, 28, 34, 35, 36, 40, 43 | T |
| SEC-012 | Envelope encryption: HKDF KEK, per-secret DEK, AEAD with AAD, `key_id` | 15 | T, R |
| SEC-013 | Master key from a 0400 file/Docker secret; refuse to start otherwise | 09, 15, 46 | T, R |
| SEC-014 | Rotation design (`key_id`); runbook for loss/rotation (tooling M5) | 15, 47 | T, D |
| SEC-016 | HTTPS by default, TLS 1.2+, self-signed bootstrap with fingerprint | 18, 32 | T |
| SEC-017 | Security headers (CSP, nosniff, referrer, frame-ancestors) | 18 | T |
| SEC-018 | OpenAPI request validation, 1 MiB body limit, problem+json without internals | 18, 19 | T |
| SEC-020 | Untrusted strings rendered as text only (lint rule) | 08, 41, 42 | T, R |
| SEC-021 | No runtime templates, no third-party scripts/fonts (offline UI) | 08, 42 | R |
| SEC-023 | No API response contains a secret (canary contract test) | 15, 19, 20, 33, 35, 36, 39 | T |
| SEC-040 | Audit records for security-relevant actions (events added as features land) | 16, 22, 33, 34, 35, 36, 37, 38 | T |
| SEC-041 | Runtime DB role has INSERT/SELECT only on audit | 12, 22 | T |
| SEC-042 | Audit hash chain, `audit verify`, retention anchors | 22 | T |
| SEC-044 | Structured JSON logs, redaction layer, canary tests | 10, 22 | T |
| SEC-064 | No telemetry or phone-home by default | 09, 16, 48 | R |
| SEC-066 | Backup runbook: encrypted archive, separate master-key export, mode 0600 | 47 | D (T in M5) |
| SEC-073 | Container hardening: non-root, read-only FS, no-new-privileges, caps dropped | 45, 46 | T, R |
| SEC-075 | No published Postgres port; generated Docker-secret passwords; separate roles | 04, 09, 46 | T, R |
| SEC-080 | Lockfiles; govulncheck + OSV + license scan block on high/critical | 05, 06, 07, 08 | T |
| SEC-081 | Base images pinned by digest and minimal | 45 | R |
| SEC-082 | Actions pinned to SHAs, read-only token, no fork secrets, branch protection | 02, 07 | R |
| SEC-083 | SBOM for every image build | 45 | T |
| SEC-085 | Secret scanning in CI; fixtures synthetic | 07, 11, 49 | T |
| SEC-088 | G1 for auth/RBAC/sessions/vault/scope/plugin-host PRs citing SEC items | 02, 50 | R |
| SEC-089 | Threat model reviewed at milestone end | 50 | D |
| SEC-024 (M2) | prepared only: secret-free job payloads, canary harness reused | 23 | |
| SEC-033 (M2) | prepared only: cancel flag and 5 s visibility in the queue | 23, 38 | |

All 33 M1-tagged items have at least one card. SEC-052…054 and SEC-065 are reserved IDs and not in scope.

## 9. OpenAPI operation groups in M1 (48 operations)

Operations tagged `x-onm-milestone: M1` in `api/openapi.yaml`; the 73 M2 operations stay on the generated `501` stub. Handler = card that implements the operations; "services" = cards that provide the backing service.

| tag | ops | operations | handler card | services |
|---|---|---|---|---|
| system | 3 | `getHealth`, `getReadiness`, `getSystemInfo` | 32 | - |
| setup | 2 | `getSetupStatus`, `completeSetup` | 33 | 27 (service) |
| auth | 8 | `login`, `logout`, `getMe`, `updateMe`, `changeOwnPassword`, `stepUp`, `listOwnSessions`, `revokeOwnSession` | 34 | 21, 25 |
| tokens | 5 | `listOwnTokens`, `createOwnToken`, `revokeOwnToken`, `listAllTokens`, `revokeAnyToken` | 36 | 26 |
| users | 10 | `listRoles`, `listUsers`, `createUser`, `getUser`, `updateUser`, `deleteUser`, `replaceUserRoles`, `resetUserPassword`, `listUserSessions`, `revokeUserSessions` | 35 | 21, 25 |
| settings | 3 | `listSettings`, `getSetting`, `updateSetting` | 37 | 16 |
| audit | 2 | `listAuditRecords`, `getAuditRecord` | 37 | 22 |
| jobs | 5 | `listJobs`, `getJob`, `listJobRuns`, `getJobRun`, `cancelJobRun` | 38 | 23 |
| sites | 10 | `listSites`, `createSite`, `getSite`, `updateSite`, `deleteSite`, `listLocations`, `createLocation`, `getLocation`, `updateLocation`, `deleteLocation` | 38 | 13 |

Total: 48 operations, each in exactly one card (verified by the generator against the YAML). Cross-cutting API behaviour (problem writer, validation, CSRF, cursors, ETag) is CARD-19, idempotency CARD-20, authn CARD-29, authz CARD-28, wiring CARD-30.

## 10. How the specs' §9 proposals map to cards

| Spec card | Plan card(s) | Change |
|---|---|---|
| SPEC-001 DB-01 | 04 | as proposed; adds `internal/platform/db/*.go` pools and `cmd_migrate` |
| DB-02 | 12 | now also depends on 17 (metrics registry) |
| DB-03 | 13 | adds the `inventory` root service files (`site*.go`) that handlers need (modlint R1) |
| DB-04 | 14 | now depends on 13 (`user_role.site_id` FK); store only, services are 21, 25, 26, 27 |
| DB-05 | 22 | depends on 10 (redaction) and 12; **no longer a dependency of the vault** (consumer-side `AuditSink`) |
| DB-06 | 15 | depends on 14 (adds FK `app_user.mfa_vault_entry_id`) and 30 (start-up hook); not on audit |
| DB-07 | 23 | depends on 14 as well (FK `created_by`, `requested_by` → `app_user`) |
| DB-08 | 24 | as proposed |
| SPEC-005 API-01 | 05 | adds `.github/dependabot.yml`; `Makefile (api targets)` → `make/api.mk`; workflow named `ci-api.yml` |
| API-02 | 19 + 20 | split: helpers (19) vs idempotency store with migration 0008 (20). **Rate limiter deferred to M2** (SEC-019 is M2, OQ-M1-04). Correlation id, body limit and headers moved to 18 (transport layer) |
| API-03 | 28 + 29 (+ 40) | split into authorisation, authentication and the router-level test harness |
| API-04 | 32 + 33 + 34 | split into system, setup, auth handlers |
| API-05 | 35 + 36 | split into users, tokens |
| API-06 / 07 / 08 / 09 | 37 / 38 / 41 / 39 | as proposed |
| SPEC-004 SEC-C1 | 21, 25, 26, 27 (+14) | split by package under `internal/auth/` |
| SEC-C2 | 28 (+40) | |
| SEC-C3 | 15 | |
| SEC-C4 | 22 | |
| SEC-C5 | 10 | adds the shared `internal/redact` package |
| SEC-C6 | 18 (+19 for validation) | |
| SEC-C7 | 07 (+45 for SBOM/image scan) | |
| SEC-C8 | 46 (+45 for image hardening) | |
| SPEC-003 P-01 | 06 | **pulled forward from M4**: lint, breaking check and Go codegen only (Python later) |
| SPEC-003 P-08 | 11 + 49 | **partly pulled forward**: SNMP-only simulator and tier-S fixtures (roadmap M1); SSH/HTTP simulation stays M4 |
| (new, not in any spec §9) | 01, 02, 03, 08, 09, 16, 17, 30, 31, 42, 43, 44, 45, 47, 48, 50 | skeleton, CI, modlint, web scaffold, config, settings, metrics, wiring, maintenance, UI cards, image, runbooks, E2E, security evidence |

## 11. Pushed out of M1

Not placed in M1 by the specs (SEC milestone tags, SPEC-001 §9, SPEC-005 §2): everything below is **M2 or later**.
- All M2 API groups (73 operations: discovery, credentials, inventory, sightings, endpoints, topology, identity, history, export, stream) and their DB cards DB-10…DB-18; SSE hub, per-session API rate limiter and SSE caps (SEC-019).
- Scheduler loop, cron evaluation, job-kind behaviour; observation ingest and reconciler; SNMP reader and its read-only wrapper (SEC-070); fuzzing (SEC-037); scope enforcement and rate ceilings (SEC-030…035); credential profiles API; JIT secret handling (SEC-015); job/secret canary over DB tables (SEC-024, harness is ready); CSV export (SEC-057, SEC-062); OUI data (SEC-086).
- UI screens other than setup, login, shell, empty inventory: users, tokens, sessions, audit and settings screens (OQ-M1-15) — M1 exposes them through the API only.
- MFA, notifications, syslog/trap (M3); plugin host, SDKs, conformance kit, Python codegen (M4); remote collectors, backup tooling, signing (M5).

## 12. Risks

| ID | Risk | Mitigation |
|---|---|---|
| R1 | `oapi-codegen` may not handle OpenAPI 3.1 (SPEC-005 R1); per-tag generation may be impossible. | CARD-05 spikes first and records the outcome; fallback is down-conversion to 3.0.3, then escalation. Handler cards 32–38 wait for the 05 decision. |
| R2 | 25 G1 PRs overwhelm owner review; 7 of 9 critical-path cards are G1. | Batch approvals (OQ-M1-07); G1 cards carry a one-paragraph summary and cite SEC items; migration cards are verbatim from SPEC-001. |
| R3 | The composition root (30) is a serial bottleneck and a merge-conflict magnet. | Registry pattern: later cards add their own files; 30 stays small and ships `apptest`. |
| R4 | Several agents allocate migrations out of order; a dev DB is left in a mixed state. | Fixed number table (§2.1); runner tolerates out-of-order in dev/test; CI always starts from an empty DB. |
| R5 | Multi-arch builds under QEMU and testcontainers make CI slow or flaky. | Image build only on pull requests, not release; cache layers; PostgreSQL via service container option (`ONM_TEST_DATABASE_URL`). |
| R6 | `go.mod`/lockfile conflicts between parallel cards. | Mechanical-tidy rule, CI tidy check, allow-list of dependencies (§14). |
| R7 | The simulator cannot realistically serve 300 devices on documentation-only address space (762 addresses) in CI. | CARD-11 chooses the runtime and records the limits; CARD-49 uses three /24s; degrade to 100 devices in PR CI and 300 nightly if needed (reported to the owner). |
| R8 | Agents "improvise" contracts when specs are silent. | Rule §2.2; gaps are collected as open questions below. |
| R9 | Self-signed certificate and setup token on the console train unsafe habits (RR-07). | Fingerprint shown in console and UI; install guide pushes operator certificates (CARD-47). |
| R10 | The UI is built against generated types and a mock, so integration issues appear late. | E2E (48) runs on every PR once its dependencies merge; UI cards use `apptest`-compatible fixtures. |

## 13. Open questions for the owner

Each has a recommended default so that cards are not blocked; none requires changing a spec unless stated.

| ID | Question | Recommendation (used in the cards) |
|---|---|---|
| OQ-M1-01 | **Empty inventory without a device API.** The exit criterion says "see an empty inventory", but `listDevices` is an M2 operation and the `device` table is M2 (SPEC-001 §9). | M1 shows a **client-side empty state** that makes no device call (CARD-44). Alternative: pull `listDevices` + `device` forward (spec change, G1). |
| OQ-M1-02 | **`/metrics` has no OpenAPI operation and SEC-001 says every route needs authentication.** | Serve `/metrics` only on a **separate management listener** (`:9100`, never published by Compose). Alternative: a bearer-token-protected `/metrics` needs a new permission and an OpenAPI change (Architect, G1). |
| OQ-M1-03 | **Idempotency replay vs secrets.** `createOwnToken` returns a token once; storing the response in `api_idempotency.response` would persist a secret (SEC-023, AC-7). | Do not store responses of `x-onm-secret-once` operations: such POSTs are executed every time even with a key (CARD-20). Alternative: replay returns `409` without the secret (new behaviour to specify). |
| OQ-M1-04 | **Rate limiter.** SPEC-005 §3.2 and API-02 include a per-session limiter, but SEC-019 is tagged M2. Login throttling (SEC-003) stays in M1. | Defer the API limiter and `429` path to M2 with the SSE caps. |
| OQ-M1-05 | **Migration runner:** in-house (~300 lines, `-- +migrate` markers as in SPEC-001 §4.18) or `pressly/goose` (MIT, different markers). | In-house: fewer dependencies, exact spec behaviour (checksum guard, NoTransaction). Needs the owner's G1 confirmation only if goose is chosen. |
| OQ-M1-06 | **Repository settings (owner only):** branch protection on `main` with the required checks from `docs/development/CI.md`, GitHub private vulnerability reporting (SPEC-004 Q11), restricting Actions to pinned SHAs. | Do this once CARD-02 merges, and extend the required-check list as each CI card lands. |
| OQ-M1-07 | **G1 review load** (25 PRs). | Review migration-only cards 13, 23, 24 as one batch against SPEC-001; allow the Reviewer agent to pre-clear mechanical checks so the owner reads only the summary. Alternative: relabel 13/23/24 as G0 because the schema is already approved (the workflow says migrations are G1). |
| OQ-M1-08 | **Database provisioning details SPEC-001 leaves open.** (a) Roles are created NOLOGIN by migration `0001`; who sets login and passwords? (b) Out-of-order migration merges. | (a) Compose init script sets them from Docker secrets (CARD-46); `testdb` does it for tests. (b) Error in production, allowed with `ONM_ENV=dev|test` (CARD-04). |
| OQ-M1-09 | **Restore verification with an empty vault.** In M1 no secret exists, so `vault verify` proves nothing. `vault_entry.purpose` has no value for a known-plaintext canary. | Add purpose `system_canary` (one SPEC-001 CHECK change, G1) and write one entry at first start. Interim: the runbook smoke test (CARD-47) creates a test entry through a test-only hook. |
| OQ-M1-10 | **Session timeout bounds** ("configurable within limits", SEC-004) are not specified. | Idle 5–120 min (default 30), absolute 1–24 h (default 12). |
| OQ-M1-11 | `auth_identity` (OIDC, M4) is listed in SPEC-001 §9 DB-04. | Create it in `0003` as the spec lists (cheap, avoids a later migration); say if you prefer it deferred. |
| OQ-M1-12 | **Go module path and version.** SPEC-003 A4 assumes `github.com/anhtn1980/opennetmanager`. | Confirm; Go = current stable 1.x at the time CARD-01 runs (≥ 1.22). |
| OQ-M1-13 | **Pulling SPEC-003 work into M1.** SPEC-003 §9 says all P-cards are M4; the roadmap and ADR-016 put `buf` and a simulator in M1. Simulator runtime (`snmpsim` container vs Go) is left to CARD-11. | Accept: P-01 (lint, breaking, Go codegen) and an SNMP-only P-08 subset in M1. |
| OQ-M1-14 | **Non-permissive or dev-only tool licences and the dependency allow-list (G1).** golangci-lint is GPL-3.0 (used as a CI binary, not linked or shipped). Approve the list in §14 as the pre-approved set for M1. | Approve golangci-lint as a CI-only tool (listed under `tools_only` in the licence policy) and the §14 allow-list. A coordinator ADR-017 ("M1 implementation stack") can record it. |
| OQ-M1-15 | **Admin UI for users, tokens, sessions, audit and settings** is not required by the exit criterion. | Defer to M2; M1 offers them through the API (documented in the install guide). A stretch card can be added if SIs need it. |
| OQ-M1-16 | **Maintenance in M1.** SPEC-001 names `maintenance.*` job kinds, but the scheduler worker is M2. | An in-process ticker with advisory locks (CARD-31); migrate to job kinds in M2. |
| OQ-M1-17 | **Changelog fragments** `docs/change-management/unreleased/` are a new convention so cards need not edit CHANGELOG (AGENT_WORKFLOW §4.2). AGENTS.md also asks every task to update status and handover files. | Cards write fragments and PR notes; the Reporter updates CHANGELOG, `CURRENT_STATUS`, `HANDOVER` from them. Confirm the folder name. |
| OQ-M1-18 | **Agent capacity.** Wave 1 has 12 cards. | Run 4–6 at a time in the order given in §3. |

## 14. Pre-approved dependency allow-list (for the G1 dependency rule)

Cards may add these without a separate G1 review; anything else is raised first.

- **Go (runtime):** `github.com/jackc/pgx/v5` (MIT), `golang.org/x/crypto` (BSD-3: argon2, hkdf, chacha20poly1305), `github.com/prometheus/client_golang` (Apache-2.0), `github.com/getkin/kin-openapi` (MIT), `github.com/oapi-codegen/runtime` (Apache-2.0), `github.com/google/uuid` (BSD-3), `gopkg.in/yaml.v3` (MIT/Apache-2.0), `google.golang.org/protobuf` and `google.golang.org/grpc` (BSD-3 / Apache-2.0).
- **Go (tests/tools):** `github.com/testcontainers/testcontainers-go` (MIT), `golang.org/x/tools` (BSD-3, modlint), `oapi-codegen` v2 (Apache-2.0), `buf` (Apache-2.0), `govulncheck` (BSD-3), `go-licenses` (Apache-2.0), `osv-scanner` (Apache-2.0), `gitleaks` (MIT), `syft` (Apache-2.0), `oasdiff` (Apache-2.0), `staticcheck`-class linters through **golangci-lint (GPL-3.0, CI binary only, OQ-M1-14)**.
- **Node (tools):** Spectral (Apache-2.0), Redocly CLI (MIT), `openapi-typescript` and `openapi-fetch` (MIT), Prism (Apache-2.0), `@apiture/openapi-down-convert` (MIT, fallback only), Playwright (Apache-2.0), `license-checker` 25.0.1 (BSD-3-Clause, development tool; [ADR-019](../../change-management/adr/ADR-019-m1-wave2-approvals.md)).
- **Web:** React, Vite, TypeScript, ESLint, Vitest, `react-router`, `@tanstack/react-query`, `i18next`/`react-i18next` (all MIT/Apache-2.0). Development only ([ADR-019](../../change-management/adr/ADR-019-m1-wave2-approvals.md)): `@eslint/js`, `typescript-eslint`, `@types/react`, `@types/react-dom`, `@types/node` (MIT) and `eslint-plugin-i18next` (ISC).
- **Test infrastructure:** `snmpsim` (BSD-2, CARD-11 if chosen), PostgreSQL 16, `distroless/static` base image, Trivy or Grype (Apache-2.0).

## 15. Owner actions outside the cards

1. Review and approve this plan (G1), answer §13, then tell the coordinator to create the issues from [ISSUES.md](ISSUES.md).
2. Enable GitHub private vulnerability reporting (SPEC-004 Q11); after CARD-02 merges, configure branch protection with the required checks (OQ-M1-06).
3. Confirm the pre-approved dependency list (OQ-M1-14).
4. After the plan is approved, the coordinator updates `ROADMAP`, `CURRENT_STATUS`, `NEXT_ACTIONS`, `CHANGELOG`, `HANDOVER` (this PR does not touch them) and may record an ADR for the M1 stack decisions.

## 16. Definition of done for M1

- All 50 cards merged with their acceptance criteria checked off and test output linked.
- `docker compose up` on a clean Linux amd64 host and an arm64 host: first start prints the setup token and TLS fingerprint; setup and login work; the empty inventory page shows in EN and VI (CARD-48 evidence).
- CI green on `main`: all required checks listed in `docs/development/CI.md`.
- `docs/runbooks/BACKUP_RESTORE.md` is drafted and its commands are exercised by the CI smoke test (CARD-47).
- `docs/security/M1_SEC_EVIDENCE.md` shows every M1 SEC item met, or a recorded owner decision for each gap (CARD-50).
- The Reporter has produced the M1 milestone report.
