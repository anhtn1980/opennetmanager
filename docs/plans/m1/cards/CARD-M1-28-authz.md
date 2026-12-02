# CARD-M1-28: Authorisation: permission map from the spec, RBAC evaluator, step-up rule

- **Spec:** SPEC-005 §9 CARD-M1-API-03 (authz part); SPEC-004 §9 SEC-C2
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-28-authz`
- **Depends on:** [CARD-M1-14](CARD-M1-14-db-auth.md), [CARD-M1-30](CARD-M1-30-app-wiring.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 5
- **Labels:** `gate:G1` `milestone:M1` `wave:5` `area:auth` `size:M`

## Goal
One source of truth for permissions: build the route→permission table from the embedded OpenAPI at start-up, evaluate effective permissions and enforce step-up. Fail closed.

## Owned paths (may modify only these)
- `internal/authz/`
- `internal/app/chain_authz.go`
- `docs/change-management/unreleased/CARD-M1-28.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-005 §3.2 (request flow), §3.3 (catalogue, matrix), D16, D18, D19, §3.7 (permission enforcement)
- SPEC-004 SEC-001, SEC-010, SEC-011
- api/openapi.yaml (`x-onm-permission`, `x-onm-step-up`, `x-onm-permission-catalogue`)
- ADR-008 amendment, ADR-015 B, ADR-016 OQ-5

## Acceptance criteria
- [ ] At start-up the package builds the table (method + route pattern → permission, step-up flag) from the embedded spec; **the server refuses to start** if a registered route has no permission or the router registers a route absent from the spec (and the reverse) (SPEC-005 §7).
- [ ] Effective permissions = union of the user's role permissions plus `export` for viewers when setting `auth.viewer_export` is true; for an API token intersected with the token scopes; `self` and `stream.subscribe` for every authenticated principal; `public` operations skip authentication (SEC-001, SEC-010).
- [ ] Step-up: for `x-onm-step-up: true` the session must satisfy `StepUpValid`; tokens get `403 step-up-not-available`; session without step-up gets `403 step-up-required` (SEC-011).
- [ ] Registers its middleware with the wiring chain registry from `internal/app/chain_authz.go` (CARD-M1-30), after authentication and before validation (order per SPEC-005 §3.2).
- [ ] Tests: role seeds in the database equal `x-onm-permission-catalogue` (closes the seed check of CARD-M1-14); evaluator unit table for viewer/operator/admin/narrow token; a spec copy with a missing permission fails the loader; step-up matrix. `go test ./internal/authz/...` and `go test -tags integration` for the seed equality.
- [ ] The full router-level role-matrix and 401 tests are delivered by CARD-M1-40. PR cites SEC-001, SEC-010, SEC-011; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-28.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-001
- SEC-010
- SEC-011

## Out of scope
- Identity-specific rules (M2).
- Per-site role enforcement (M5).
- The router-level test harness (CARD-M1-40).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
