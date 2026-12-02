# Repository layout and parallel-work conventions

Written by CARD-M1-01. The authoritative rationale is [M1_PLAN §2 and §5](../plans/m1/M1_PLAN.md); if this file and the plan disagree, the plan wins and this file is fixed.

## Directory layout

| Path | Purpose |
|---|---|
| `cmd/` | One directory per binary. `cmd/onm-server` is the server; sub-commands self-register. |
| `internal/` | Go packages private to the module (domain modules, platform, `version`). Each owning card creates its own subdirectory. |
| `api/` | OpenAPI contract (`api/openapi.yaml`, owned by the Architect). |
| `proto/` | gRPC plugin contract (owned by the Architect). |
| `web/` | React/TypeScript UI. |
| `sdk/` | Plugin SDK (reserved). |
| `deploy/` | Docker, compose and runbooks. |
| `tools/` | Developer and CI tools (`modlint`, `apigen`, ...). |
| `test/` | Cross-module tests (integration, E2E). |
| `testdata/` | Synthetic fixtures only (RFC 5737/3849 addresses, RFC 7042 MACs, `example.net`, enterprise OID 32473). |
| `docs/` | Specs, ADRs, plans, status and handover. |
| `make/` | Make fragments (see below). |

Directories are created by the card that first needs them, not in advance.

## Shared-file policy

Every path has exactly one owning card (M1_PLAN §5). Do not edit a file you do not own.

- `go.mod` / `go.sum`: changed only by `go mod tidy` as a result of your own imports; on a rebase conflict re-run `go mod tidy`, never hand-merge. New direct dependencies must be on the allow-list (M1_PLAN §14).
- `web/package*.json`: same rule with `npm install`.
- CHANGELOG, `CURRENT_STATUS`, `NEXT_ACTIONS`, `HANDOVER`, ADRs, specs, `api/openapi.yaml`, `proto/`: Reporter/Architect only.
- Generated code is never edited by hand; `make gen` regenerates it and CI checks for drift.
- If a spec is wrong or silent, stop and report (AGENT_WORKFLOW §4.6); do not edit it to make code fit.

## Make fragment contract

The top-level `Makefile` only aggregates. It defines these variables (each entry is a target name) and includes `make/*.mk` before the aggregate rules:

| Variable | Aggregate target |
|---|---|
| `FMT_TARGETS` | `fmt-check` |
| `LINT_TARGETS` | `lint` |
| `TEST_UNIT_TARGETS` | `test-unit` |
| `TEST_CONTRACT_TARGETS` | `test-contract` |
| `INTEGRATION_TARGETS` | `test-integration` |
| `GEN_TARGETS` | `gen` |
| `GEN_CHECK_TARGETS` | `gen-check` |
| `BUILD_TARGETS` | `build` |

`check` = `fmt-check` + `lint` + `test-unit` + `gen-check`.

Rules for a fragment `make/<concern>.mk`:

1. Owned by exactly one card; named after its concern.
2. Only appends with `+=` and defines its own prefixed targets (`<concern>-...`); never redefines an aggregate target or variable with `:=`.
3. Declares its targets `.PHONY` unless they produce files.
4. Workflows call `make` targets only, so new tests join CI by appending to a variable.

## Test layers

| Layer | Convention | Run with |
|---|---|---|
| Unit | plain `go test ./...`, no build tag | `make test-unit` |
| Integration | `//go:build integration` | `make test-integration` |
| Contract | `//go:build contract` | `make test-contract` |

Database tests use the shared harness `internal/platform/db/testdb` (CARD-M1-04).

## Migration numbers (`internal/platform/db/migrations/`)

| No. | Card |
|---|---|
| 0001 | CARD-M1-04 |
| 0002 | CARD-M1-13 |
| 0003 | CARD-M1-14 |
| 0004 | CARD-M1-22 |
| 0005 | CARD-M1-15 |
| 0006 | CARD-M1-23 |
| 0007 | CARD-M1-24 |
| 0008 | CARD-M1-20 |
| 0009 | reserved for an M1 corrective migration (G1) |
| 0010+ | M2, per SPEC-001 §9 |

Gaps are legal. One file per card; `embed.go` (CARD-M1-04) embeds `*.sql`, so no index needs editing.

## Sub-commands

Each `onm-server` command is one file `cmd/onm-server/cmd_<name>.go` that calls `Register(Command{...})` from `init()`. Add a command by adding a file; never edit `main.go` or `registry.go`.

## Unreleased changelog fragments

Cards do not edit `CHANGELOG.md`. Each card adds `docs/change-management/unreleased/CARD-M1-NN.md` containing Keep-a-Changelog style entries (`### Added`, `### Changed`, ...). The Reporter folds fragments into the changelog. Handover notes go in the PR description.

## Branches and PRs

`agent/CARD-M1-NN-<slug>`; one card = one PR, under 400 changed lines excluding generated code and snapshots.
