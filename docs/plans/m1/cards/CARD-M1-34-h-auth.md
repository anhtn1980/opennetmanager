# CARD-M1-34: Handlers: login, logout, me, password, step-up, own sessions

- **Spec:** SPEC-005 §9 CARD-M1-API-04 (auth part)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-34-h-auth`
- **Depends on:** [CARD-M1-29](CARD-M1-29-authn.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 6 · **on the critical path**
- **Labels:** `gate:G1` `milestone:M1` `wave:6` `area:api` `size:M` `critical-path`

## Goal
The authentication operations of the UI.

## Owned paths (may modify only these)
- `internal/api/handlers/auth/`
- `internal/app/mount_auth.go`
- `docs/change-management/unreleased/CARD-M1-34.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- api/openapi.yaml tag `auth`
- SPEC-005 §4.4, D16, D17, D19, `Session`/`Me` schemas
- SPEC-004 SEC-002, SEC-003, SEC-004, SEC-011, SEC-040

## Acceptance criteria
- [ ] `login` sets the `__Host-onm_session` cookie via the session helper, rotates the id, audits success and failure with generic client errors (`login-failed`), and never reveals whether the account exists (SEC-003, SEC-004).
- [ ] `logout` invalidates the session server-side; `getMe`/`updateMe` (display name, locale, email) ; `changeOwnPassword` verifies the current password, applies the policy, invalidates other sessions and rotates the current one (SEC-004).
- [ ] `stepUp` re-checks the password and marks the session for 5 minutes (SEC-011); not available for token principals.
- [ ] `listOwnSessions`/`revokeOwnSession` expose the public id = base64url(id_hash), never the raw cookie value.
- [ ] Audit actions per `x-onm-audit` in the spec are written for every state-changing operation (SEC-040).
- [ ] Vertical tests via `apptest`: login → me → step-up → change password → old session rejected; CSRF header required on cookie writes. `go test ./internal/api/handlers/auth/...`. PR cites SEC-002, SEC-003, SEC-004, SEC-011, SEC-040; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-34.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-002
- SEC-003
- SEC-004
- SEC-011
- SEC-040

## OpenAPI operations implemented (8)
- `login`
- `logout`
- `getMe`
- `updateMe`
- `changeOwnPassword`
- `stepUp`
- `listOwnSessions`
- `revokeOwnSession`

## Out of scope
- MFA (M3), OIDC (M4).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#76](https://github.com/anhtn1980/opennetmanager/pull/76) finding 8: the validator lets a weak or stale `If-Match` through; each handler must call `CheckIfMatch`, and nothing enforces the call. Test it for `updateMe`.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
