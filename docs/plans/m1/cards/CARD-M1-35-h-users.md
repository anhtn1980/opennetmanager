# CARD-M1-35: Handlers: users, roles and user sessions

- **Spec:** SPEC-005 §9 CARD-M1-API-05 (users part)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-35-h-users`
- **Depends on:** [CARD-M1-29](CARD-M1-29-authn.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 6
- **Labels:** `gate:G1` `milestone:M1` `wave:6` `area:api` `size:M`

## Goal
Administrator operations on users and role assignments.

## Owned paths (may modify only these)
- `internal/api/handlers/users/`
- `internal/app/mount_users.go`
- `docs/change-management/unreleased/CARD-M1-35.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- api/openapi.yaml tag `users`
- SPEC-005 §4.4 (`User`, `RoleAssignment`, `Role`), §3.3, D19
- SPEC-004 SEC-010, SEC-011, SEC-040
- SPEC-001 §4.3

## Acceptance criteria
- [ ] Operations: `listRoles`, `listUsers`, `createUser`, `getUser`, `updateUser`, `deleteUser`, `replaceUserRoles`, `resetUserPassword`, `listUserSessions`, `revokeUserSessions`; every write needs admin plus step-up as declared in the spec (SEC-011).
- [ ] Responses never contain `password_hash`, `mfa_vault_entry_id` or `failed_logins` (SEC-023); the password in create/reset is `writeOnly` and goes through the password policy.
- [ ] Removing or disabling the last active admin returns `409 last-admin` (problem code exists in the spec).
- [ ] ETag/If-Match on `PATCH`/`PUT`/`DELETE` per D12; role changes and password resets revoke the user's sessions; each action audited (`user.create`, `user.update`, `user.delete`, `user.roles.replace`, `user.password.reset`, `session.revoke`) (SEC-040).
- [ ] Vertical tests via `apptest` incl. last-admin and step-up-required paths. `go test ./internal/api/handlers/users/...`. PR cites SEC-010, SEC-011, SEC-023, SEC-040; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-35.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-010
- SEC-011
- SEC-023
- SEC-040

## OpenAPI operations implemented (10)
- `listRoles`
- `listUsers`
- `createUser`
- `getUser`
- `updateUser`
- `deleteUser`
- `replaceUserRoles`
- `resetUserPassword`
- `listUserSessions`
- `revokeUserSessions`

## Out of scope
- Per-site role scoping (M5).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#76](https://github.com/anhtn1980/opennetmanager/pull/76) finding 8: the validator lets a weak or stale `If-Match` through; each handler must call `CheckIfMatch`, and nothing enforces the call. Test it for `updateUser`, `deleteUser` and `replaceUserRoles`.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
