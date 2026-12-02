# CARD-M1-01: Repository skeleton, Go module and Make contract

- **Spec:** ADR-002 follow-up M1-01; SPEC-003 A4
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-01-repo-skeleton`
- **Depends on:** none (first card)
- **Estimate:** S (≤ ½ day)
- **Wave:** 0 · **on the critical path**
- **Labels:** `gate:G0` `milestone:M1` `wave:0` `area:platform` `size:S` `critical-path`

## Goal
Create the monorepo root that every other card builds on: Go module, `cmd/onm-server` with a sub-command registry, the Makefile aggregation contract and the layout document. Nothing else.

## Owned paths (may modify only these)
- `go.mod`
- `go.sum`
- `.gitignore`
- `.editorconfig`
- `Makefile`
- `make/core.mk`
- `cmd/onm-server/main.go`
- `cmd/onm-server/registry.go`
- `cmd/onm-server/cmd_version.go`
- `internal/version/`
- `sdk/README.md`
- `docs/development/REPO_LAYOUT.md`
- `docs/change-management/unreleased/CARD-M1-01.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- ADR-002
- docs/development/CODING_STANDARDS.md
- SPEC-003 §10 A4 (module path)
- project-manifest.json (repository field)

## Acceptance criteria
- [ ] `go.mod` declares module `github.com/anhtn1980/opennetmanager` (SPEC-003 A4; the owner confirms in OQ-M1-12) and the current stable Go 1.x (>= 1.22 for `net/http` routing patterns).
- [ ] `cmd/onm-server` has a sub-command registry: each command is one file `cmd_<name>.go` that self-registers in `init()`; `onm-server version` prints build info injected by `-ldflags` (package `internal/version`). Other cards add commands by adding a file, never by editing `main.go`.
- [ ] `Makefile` defines the aggregate targets `fmt-check`, `lint`, `test-unit`, `test-contract`, `test-integration`, `gen`, `gen-check`, `build`, `check` (= fmt-check + lint + test-unit + gen-check) as the sum of variables (`LINT_TARGETS`, `TEST_UNIT_TARGETS`, `INTEGRATION_TARGETS`, `GEN_TARGETS`, ...) that each `make/*.mk` fragment appends to (`-include make/*.mk` before the aggregate rules). A fragment is owned by exactly one card.
- [ ] Test-tag convention documented and wired: unit = plain `go test ./...`; integration = `//go:build integration` run by `make test-integration`; contract = `//go:build contract` run by `make test-contract`.
- [ ] `docs/development/REPO_LAYOUT.md` documents: directory layout (`cmd/ internal/ api/ proto/ web/ sdk/ deploy/ tools/ test/ testdata/ docs/`), the shared-file policy, the Make fragment contract, the migration-number table, and the unreleased-changelog fragment convention (see M1_PLAN §2).
- [ ] `go build ./... && go test ./...` pass: `make check`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-01.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- none directly (still subject to SEC-088 review if it touches a G1 area)

## Out of scope
- Module directories under `internal/` (each owning card creates its own).
- Linters and CI (CARD-M1-02, -03).
- Any dependency other than the standard library.
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
