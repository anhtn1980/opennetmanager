# CARD-M1-03: Module-boundary lint

- **Spec:** ADR-002 consequences; SPEC-001 §3.1
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-03-modlint`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:platform` `size:S`

## Goal
Enforce the modular-monolith boundaries mechanically so parallel agents cannot couple modules by accident.

## Owned paths (may modify only these)
- `tools/modlint/`
- `make/modlint.mk`
- `docs/change-management/unreleased/CARD-M1-03.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- ADR-002
- SPEC-001 §3.1 (one owner module per table) and the `Owner:` lines of §4
- SPEC-005 §9 (handlers call module services, never tables)

## Acceptance criteria
- [ ] `tools/modlint` (Go, `go/packages`) reads `tools/modlint/rules.yaml` and fails on: (R1) a package importing another module's non-root package (cross-module imports only via the module root package; shared packages `internal/platform/*`, `internal/logging`, `internal/redact`, `internal/version`, `internal/api/gen/*` are exempt); (R2) `internal/api/handlers/*` importing any `*/store` package; (R3) `internal/**` importing `sdk/**`, `plugins/**` or `tools/**`, and `sdk/**`, `plugins/**` importing `internal/**`; (R4) domain modules importing `internal/api/**`, `internal/httpserver`, `internal/app`; (R5) pgx / `database/sql` imported outside the allow-list in `rules.yaml` (store packages, `internal/platform/**`, `internal/audit`, `internal/history`).
- [ ] `rules.yaml` lists every module named in SPEC-001 §4 owners (platform, inventory, collector, auth, audit, vault, discovery, scheduler, history, ingest, identity, l2l3, endpoints, topology, pluginhost, metrics) plus the M1 packages (`api`, `authz`, `httpserver`, `logging`, `redact`, `app`); a module that does not exist yet is allowed.
- [ ] Table-driven tests with fixture packages under `tools/modlint/testdata/` prove each rule fires and each exemption passes.
- [ ] `make lint` includes `modlint` through `LINT_TARGETS += modlint` in `make/modlint.mk`; `go run ./tools/modlint ./...` exits 0 on the current tree.
- [ ] Violation messages name the rule, the importing file and the allowed alternative.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-03.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- none directly (still subject to SEC-088 review if it touches a G1 area)

## Out of scope
- golangci-lint configuration (CARD-M1-02).
- Rules for SDK/plugin packages beyond R3 (M4).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
