# CARD-M1-40: Contract test: 401, role matrix and step-up over every operation

- **Spec:** SPEC-005 §9 CARD-M1-API-03 (test harness); SPEC-004 SEC-001, SEC-010, SEC-011
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-40-test-authz`
- **Depends on:** [CARD-M1-28](CARD-M1-28-authz.md), [CARD-M1-32](CARD-M1-32-h-system.md), [CARD-M1-33](CARD-M1-33-h-setup.md), [CARD-M1-34](CARD-M1-34-h-auth.md), [CARD-M1-35](CARD-M1-35-h-users.md), [CARD-M1-36](CARD-M1-36-h-tokens.md), [CARD-M1-37](CARD-M1-37-h-settings-audit.md), [CARD-M1-38](CARD-M1-38-h-jobs-sites.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 7 · **on the critical path**
- **Labels:** `gate:G1` `milestone:M1` `wave:7` `area:test` `size:M` `critical-path`

## Goal
Table-driven proof that default-deny, RBAC and step-up hold for all 121 operations.

## Owned paths (may modify only these)
- `test/contract/authz/`
- `docs/change-management/unreleased/CARD-M1-40.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-005 §3.3 (matrix), §3.7, §7
- SPEC-004 §8 (role matrix over every operation)
- api/openapi.yaml (`x-onm-permission-catalogue`, `x-onm-step-up`)

## Acceptance criteria
- [ ] Build tag `contract`, runs against `apptest` with a real database. For every operation in the spec (M1 and M2): unauthenticated → `401` unless `public` (SEC-001); for viewer, operator, admin, admin-without-step-up and a narrow token the expected status class is **computed from the catalogue**, not hard-coded: allowed → not 401/403 (an M2 operation still returns `501` after authorisation), denied → `403 permission-denied`, step-up missing → `403 step-up-required`, token → `403 step-up-not-available`.
- [ ] Setting `auth.viewer_export` adds `export` for viewers (SEC-010 / ADR-016 OQ-5).
- [ ] A test proves the harness itself: a mutated copy of the spec (permission removed, step-up flipped) makes it fail.
- [ ] Result matrix is attached to the PR and uploaded as a CI artifact. `make test-contract`. PR cites SEC-001, SEC-010, SEC-011; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-40.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-001
- SEC-010
- SEC-011

## Out of scope
- Secret canary (CARD-M1-39).
- Identity-specific rules (M2).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
