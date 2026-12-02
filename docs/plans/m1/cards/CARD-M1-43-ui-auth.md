# CARD-M1-43: UI: setup, login, step-up dialog, session expiry

- **Spec:** M1 scope (UI shell: login); SPEC-004 SEC-004, SEC-011
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-43-ui-auth`
- **Depends on:** [CARD-M1-42](CARD-M1-42-ui-shell.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 4
- **Labels:** `gate:G1` `milestone:M1` `wave:4` `area:web` `size:M`

## Goal
The authentication screens.

## Owned paths (may modify only these)
- `web/src/features/auth/`
- `docs/change-management/unreleased/CARD-M1-43.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-005 §3.8 rules 2, 6; `login`, `completeSetup`, `stepUp`, `changeOwnPassword` operations
- SPEC-004 SEC-002, SEC-003, SEC-004, SEC-011
- CARD-M1-42 (shell, i18n)

## Acceptance criteria
- [ ] First-run `/setup` screen (asks for the setup token printed on the server console, username, display name, password with live policy hints), `/login` screen with generic error text for `login-failed` and a throttled message with the `Retry-After` value, logout, session-expired redirect, change-password form.
- [ ] Step-up dialog registered with the client wrapper (CARD-M1-41): password prompt, retry of the failed request once.
- [ ] All strings via i18n keys in EN and VI; error messages map from problem `code`; password fields `autocomplete` attributes correct; no password in the DOM after submit or in browser storage; the setup token is never stored.
- [ ] Vitest component tests with the mock fixtures; keyboard navigation and focus order verified.
- [ ] PR cites SEC-003, SEC-004, SEC-011 (UI side); labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-43.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-003
- SEC-004
- SEC-011

## Out of scope
- MFA screens (M3).
- User, token, session management screens (M2, OQ-M1-15).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
