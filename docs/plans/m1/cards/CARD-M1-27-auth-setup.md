# CARD-M1-27: First-run setup service (one-time setup token)

- **Spec:** SPEC-004 §9 SEC-C1 (first-run setup)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-27-auth-setup`
- **Depends on:** [CARD-M1-14](CARD-M1-14-db-auth.md), [CARD-M1-16](CARD-M1-16-settings.md), [CARD-M1-21](CARD-M1-21-auth-password.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 4
- **Labels:** `gate:G1` `milestone:M1` `wave:4` `area:auth` `size:S`

## Goal
Create the first administrator safely: a one-time setup token printed on first start, disabled permanently afterwards.

## Owned paths (may modify only these)
- `internal/auth/setup/`
- `docs/change-management/unreleased/CARD-M1-27.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 SEC-007, SEC-002
- SPEC-005 §4.4 (`SetupStatus`, `SetupRequest`), problems `setup-token-invalid`, `setup-completed`
- SPEC-001 §4.3, §4.2 (site #1 seed)

## Acceptance criteria
- [ ] On first start with no users and no `setup.completed`, the service generates a random setup token, stores only its hash in the internal setting `setup.token_hash`, and prints the plaintext once to the server console through a dedicated console-notice writer that bypasses structured logging (so it is not a JSON log field). It is never written to a file, the database or the audit log (SEC-007).
- [ ] `Complete(ctx, token, admin)` validates the token in constant time, applies the password policy, creates the admin user with role `admin`, sets `setup.completed=true` in the same transaction and invalidates the token; every later call returns `setup-completed` (HTTP 410). Failed attempts are throttled and audited.
- [ ] No default credentials exist anywhere (grep test over migrations and seeds). A restart after completion never prints a token.
- [ ] Tests: happy path, wrong/old token, double completion race (exactly one wins), restart behaviour, token never in DB in plaintext (canary). `go test ./internal/auth/setup/...` + integration. PR cites SEC-007; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-27.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-007

## Out of scope
- HTTP handler (CARD-M1-33).
- Site creation on setup beyond using seeded site #1.
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74): use `settings.Update` and `tx.Set`.
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) re-review C: `Tx.Set` neither returns the replaced value nor takes a precondition, so "exactly one completion wins" needs this card's own lock or constraint (or an extension of `Tx`).
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) re-review D: if the callback writes its own audit records through `tx.DB`, do so after its `tx.Set` calls; the opposite order can deadlock against a concurrent settings write.
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) re-review E: do not roll back a savepoint that contains a `Set`; the rule is not enforced, and breaking it audits a change that did not happen.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
