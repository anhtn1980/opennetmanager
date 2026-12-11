# CARD-M1-25: Session service and login throttling

- **Spec:** SPEC-004 §9 SEC-C1 (sessions, throttling)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-25-auth-session`
- **Depends on:** [CARD-M1-14](CARD-M1-14-db-auth.md), [CARD-M1-21](CARD-M1-21-auth-password.md), [CARD-M1-16](CARD-M1-16-settings.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 4
- **Labels:** `gate:G1` `milestone:M1` `wave:4` `area:auth` `size:M`

## Goal
Server-side sessions with the SEC-004 cookie rules, step-up marking and login throttling.

## Owned paths (may modify only these)
- `internal/auth/session/`
- `internal/auth/throttle/`
- `docs/change-management/unreleased/CARD-M1-25.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 SEC-003, SEC-004, SEC-011 (step-up window 5 min)
- SPEC-001 §4.3 (`user_session`, `app_user.failed_logins`)
- SPEC-005 D16, D19, `login-failed` problem, `Session` schema (public id = base64url(`id_hash`))

## Acceptance criteria
- [ ] Opaque session id >= 128-bit random; only its SHA-256 is stored; cookie attributes produced by a helper: name `__Host-onm_session`, `Path=/`, `Secure`, `HttpOnly`, `SameSite=Strict`, no `Domain` (SEC-004).
- [ ] Id rotation on login and on privilege change (role or password change); idle timeout (default 30 min) and absolute timeout (default 12 h) read from settings through an interface with the bounds of OQ-M1-10; logout and password change invalidate server-side; list and revoke own and (for admins) other users' sessions.
- [ ] `MarkStepUp(session)` sets `step_up_at`; `StepUpValid(session, now)` is true for 5 minutes (SEC-011).
- [ ] Throttling: per account and per source IP exponential delay with a ceiling and no permanent lock-out of the admin; every failure and every throttle decision is sent to the audit sink; error results are generic (`login-failed`), and the unknown-user path does equal work (SEC-003). Counters exposed as metrics.
- [ ] Provide a bounded, process-wide limit on concurrent password verifications (ADR-021). Known-user checks and unknown-user dummy checks use the same limit, and cancellation while waiting does not consume a verification slot.
- [ ] Tests with a fake clock: timeouts, rotation, step-up expiry, throttle curve, user enumeration timing guard (statistical bound), session fixation attempt. `go test ./internal/auth/session/... ./internal/auth/throttle/...` plus integration against `auth/store`.
- [ ] PR cites SEC-003, SEC-004, SEC-011; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-25.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-003
- SEC-004
- SEC-011

## Out of scope
- HTTP handlers (CARD-M1-34).
- MFA (M3).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) finding 4 (Architect decides before CARD-M1-25 and CARD-M1-30): CARD-M1-09 also has `session.idle_timeout`, `session.absolute_timeout` and `telemetry.update_check`; no document says whether configuration or the setting wins.
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) finding 5: `idle <= absolute` is not enforced across `auth.session.idle_minutes` and `auth.session.absolute_hours`; apply both limits independently so the absolute one always caps the session.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
