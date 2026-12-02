# CARD-M1-29: Authentication middleware: cookie sessions and bearer tokens

- **Spec:** SPEC-005 §9 CARD-M1-API-03 (authn part)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-29-authn`
- **Depends on:** [CARD-M1-25](CARD-M1-25-auth-session.md), [CARD-M1-26](CARD-M1-26-auth-token.md), [CARD-M1-30](CARD-M1-30-app-wiring.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 5 · **on the critical path**
- **Labels:** `gate:G1` `milestone:M1` `wave:5` `area:auth` `size:M` `critical-path`

## Goal
Turn a cookie or bearer credential into a `Principal` on the request context, or return 401.

## Owned paths (may modify only these)
- `internal/api/authn/`
- `internal/app/chain_authn.go`
- `docs/change-management/unreleased/CARD-M1-29.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-005 §3.2, D16, D17
- SPEC-004 SEC-001, SEC-004, SEC-005, SEC-006
- internal/auth/session and internal/auth/token (merged)

## Acceptance criteria
- [ ] `Principal` type and context accessors (user id, roles, token scopes, `IsToken`, session id) used by all handler cards.
- [ ] Cookie path: look up the session hash, enforce idle/absolute timeouts, touch `last_seen_at`, rotate when required; bearer path: `Authorization: Bearer onm_…`; both absent on a non-public operation → `401 unauthenticated` (problem+json) (SEC-001).
- [ ] Default deny: operations are public only if the permission table says `public`; an unknown route is `404` without leaking whether it exists for authenticated principals only.
- [ ] CSRF check from `internal/api/httpx` runs for cookie principals; bearer principals are exempt (SPEC-005 D17).
- [ ] Registers into the wiring chain from `internal/app/chain_authn.go`.
- [ ] Tests: cookie/bearer/none × public/non-public; expired and revoked credentials; session fixation; a cookie without the `__Host-` prefix is ignored. `go test ./internal/api/authn/...`. PR cites SEC-001, SEC-004, SEC-005, SEC-006; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-29.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-001
- SEC-004
- SEC-005
- SEC-006

## Out of scope
- Authorisation and step-up (CARD-M1-28).
- OIDC (M4).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
