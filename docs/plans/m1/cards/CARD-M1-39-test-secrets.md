# CARD-M1-39: Contract test: no secret in any response (canary)

- **Spec:** SPEC-005 §9 CARD-M1-API-09; SPEC-004 §8
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-39-test-secrets`
- **Depends on:** [CARD-M1-33](CARD-M1-33-h-setup.md), [CARD-M1-34](CARD-M1-34-h-auth.md), [CARD-M1-35](CARD-M1-35-h-users.md), [CARD-M1-36](CARD-M1-36-h-tokens.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 7
- **Labels:** `gate:G0` `milestone:M1` `wave:7` `area:test` `size:S`

## Goal
Prove SEC-023 for every operation implemented in M1.

## Owned paths (may modify only these)
- `test/contract/secrets/`
- `docs/change-management/unreleased/CARD-M1-39.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-005 §3.7 (secret canary test), D21
- SPEC-004 SEC-023, §8
- test/canary (CARD-M1-10)

## Acceptance criteria
- [ ] Build tag `contract`. Creates fixture objects containing canary secrets (passwords, setup token, API token, user reset password) through the real handlers via `apptest`, then calls every M1 operation as admin and scans response bodies, headers and `Set-Cookie` values, log buffers and a `pg_dump --data-only` output for the canaries; the only permitted occurrence is the `x-onm-secret-once` field in the single `createOwnToken` response.
- [ ] Walks the embedded spec: every property named `password`, `*_passphrase`, `community`, `private_key`, `secret`, `setup_token` is `writeOnly` (mirrors the Spectral rule).
- [ ] `make test-contract` runs it in `ci-go.yml`. The test is data-driven so M2 handlers are covered automatically when they merge (operations still returning `501` are skipped explicitly and listed).
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-39.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-023

## Out of scope
- Role-matrix and 401 tests (CARD-M1-40).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
