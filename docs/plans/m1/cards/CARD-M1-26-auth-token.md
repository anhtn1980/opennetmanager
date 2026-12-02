# CARD-M1-26: API token service

- **Spec:** SPEC-004 §9 SEC-C1 (tokens)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-26-auth-token`
- **Depends on:** [CARD-M1-14](CARD-M1-14-db-auth.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 4
- **Labels:** `gate:G1` `milestone:M1` `wave:4` `area:auth` `size:S`

## Goal
Create, verify, narrow and revoke API tokens according to SEC-006.

## Owned paths (may modify only these)
- `internal/auth/token/`
- `docs/change-management/unreleased/CARD-M1-26.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 SEC-006, SEC-011
- SPEC-001 §4.3 (`api_token`)
- SPEC-005 D19, OQ-7, schemas `ApiToken`, `ApiTokenCreated` (`x-onm-secret-once`)

## Acceptance criteria
- [ ] Token format `onm_` + >= 256-bit random (base64url); only its SHA-256 is stored; the plaintext is returned once by `Create` and never again; `prefix` (first 8 chars) is stored for display (SEC-006).
- [ ] Mandatory expiry, maximum 365 days (constructor rejects longer and "never"); scopes must be a subset of the creator's effective permissions (validated against the catalogue via an interface), otherwise `permission-denied`; revoke one or all of a user's tokens.
- [ ] `Authenticate(ctx, raw)` is constant-time on the hash lookup, rejects revoked/expired tokens, updates `last_used_at`/`last_used_ip` at most once per minute.
- [ ] Tokens cannot satisfy step-up (`step-up-not-available`, OQ-7): the service exposes `IsToken` on the principal so authz can enforce this.
- [ ] Tests: hash only in DB (canary), expiry, scope narrowing, once-only plaintext, rate-limited `last_used` updates. `go test ./internal/auth/token/...` + integration. PR cites SEC-006; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-26.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-006

## Out of scope
- HTTP handlers (CARD-M1-36).
- Token use in the request chain (CARD-M1-29).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
