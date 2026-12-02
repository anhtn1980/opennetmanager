# CARD-M1-36: Handlers: own and admin API tokens

- **Spec:** SPEC-005 §9 CARD-M1-API-05 (tokens part)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-36-h-tokens`
- **Depends on:** [CARD-M1-29](CARD-M1-29-authn.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 6
- **Labels:** `gate:G1` `milestone:M1` `wave:6` `area:api` `size:S`

## Goal
Token management operations.

## Owned paths (may modify only these)
- `internal/api/handlers/tokens/`
- `internal/app/mount_tokens.go`
- `docs/change-management/unreleased/CARD-M1-36.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- api/openapi.yaml tag `tokens`
- SPEC-005 §4.4 (`ApiToken`, `ApiTokenCreated`), D19, OQ-7
- SPEC-004 SEC-006, SEC-011, SEC-023

## Acceptance criteria
- [ ] `listOwnTokens`, `createOwnToken` (step-up), `revokeOwnToken`, `listAllTokens`, `revokeAnyToken` per the spec; the plaintext token appears only in the `createOwnToken` response (`x-onm-secret-once`) and never in lists, logs, audit details or idempotency storage (SEC-006, SEC-023).
- [ ] Token requests made with a token principal are refused for step-up operations (`step-up-not-available`).
- [ ] Audit: `token.create`, `token.revoke`; no token material in details (SEC-040).
- [ ] Vertical tests via `apptest`; canary check of the response of every list operation. `go test ./internal/api/handlers/tokens/...`. PR cites SEC-006, SEC-011, SEC-023; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-36.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-006
- SEC-011
- SEC-023
- SEC-040

## OpenAPI operations implemented (5)
- `listOwnTokens`
- `createOwnToken`
- `revokeOwnToken`
- `listAllTokens`
- `revokeAnyToken`

## Out of scope
- Admin automation tokens that can do step-up actions (OQ-7, later).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
