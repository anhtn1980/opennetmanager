# CARD-M1-05: OpenAPI toolchain: lint, codegen (Go, TS), drift and breaking-change checks, mock

- **Spec:** SPEC-005 §9 CARD-M1-API-01
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-05-api-toolchain`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:api` `size:M`

## Goal
Make `api/openapi.yaml` the enforced contract: lint it, generate Go server stubs and the TypeScript types from it, fail CI on drift, and give the UI a mock server.

## Owned paths (may modify only these)
- `api/redocly.yaml`
- `tools/apigen/`
- `internal/api/gen/`
- `web/src/api/gen/`
- `.github/workflows/ci-api.yml`
- `make/api.mk`
- `.github/dependabot.yml`
- `docs/change-management/unreleased/CARD-M1-05.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- api/openapi.yaml
- api/.spectral.yaml
- SPEC-005 §3.7 (codegen and CI plan), §4.6 (ruleset), §7, §8, §10 R1
- ADR-007
- ADR-016

## Acceptance criteria
- [ ] **Spike first (record the result in the PR and in `tools/apigen/README.md`):** Go server generation with `oapi-codegen` v2 from the 3.1 document; if it fails, down-convert to 3.0.3 in the build (`@apiture/openapi-down-convert`) and generate from that. If neither works, stop and escalate to the owner (SPEC-005 R1).
- [ ] **Generation layout (decision this card must deliver):** one generated package per OpenAPI tag under `internal/api/gen/<tag>/` (strict-server interface per group), so each handler card implements only its own tag, plus an embedded copy of the (down-converted if needed) spec exposed by `internal/api/gen/spec`. If per-tag generation is impossible, the card must instead deliver a generated `Unimplemented` base type that lets the M2 groups return `501`, and document it. This is the contract on which CARD-M1-30…38 depend.
- [ ] `make api-lint` runs Redocly `recommended` and Spectral with `api/.spectral.yaml` with zero warnings; a one-line script checks that the Spectral permission list equals `x-onm-permission-catalogue` (SPEC-005 §4.6).
- [ ] `make api-gen` generates `internal/api/gen/**` and `web/src/api/gen/schema.d.ts` (`openapi-typescript`); `make gen-check` fails on `git diff` after regeneration (drift check). The generated TS type-checks with `tsc --strict --noEmit`.
- [ ] `make api-breaking` runs `oasdiff breaking` against the base branch spec; a breaking diff fails unless the PR has label `gate:G1` and bumps `info.version` (SPEC-005 §3.6).
- [ ] `make api-mock` starts Prism on `api/openapi.yaml` (documented in `tools/apigen/README.md`); one smoke request is checked in CI.
- [ ] `.github/workflows/ci-api.yml` runs lint, gen-check, breaking and mock smoke on every pull request (no path filter). `.github/dependabot.yml` covers `gomod`, `npm` (`tools/apigen`, `web`), `docker`, `github-actions`.
- [ ] Node tooling lives only in `tools/apigen/package.json` (+ lockfile); `web/package.json` is not touched by this card.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-05.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-010
- SEC-080

## Out of scope
- Handler code (CARD-M1-32…38).
- The hand-written UI client wrapper (CARD-M1-41).
- Any change to `api/openapi.yaml` or `api/.spectral.yaml` (contract changes go back to the Architect, G1).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
