# CARD-M1-14: Auth tables: migration 0003, role seed, auth store

- **Spec:** SPEC-001 §9 CARD-M1-DB-04; SPEC-004 §9 SEC-C1 (store part)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-14-db-auth`
- **Depends on:** [CARD-M1-13](CARD-M1-13-db-site.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 3
- **Labels:** `gate:G1` `milestone:M1` `wave:3` `area:auth` `size:M`

## Goal
Create the identity and access tables and the repositories behind users, roles, sessions and API tokens.

## Owned paths (may modify only these)
- `internal/platform/db/migrations/0003_auth_init.sql`
- `internal/platform/db/schema/app_user.json`
- `internal/platform/db/schema/role.json`
- `internal/platform/db/schema/user_role.json`
- `internal/platform/db/schema/user_session.json`
- `internal/platform/db/schema/api_token.json`
- `internal/platform/db/schema/auth_identity.json`
- `internal/auth/store/`
- `docs/change-management/unreleased/CARD-M1-14.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §4.3 (`app_user`, `role`, `user_role`, `auth_identity`, `user_session` incl. `step_up_at`, `api_token` incl. `last_used_ip`), §3.2, §4.18, §7 AC-4
- SPEC-004 SEC-002, SEC-004, SEC-006
- SPEC-005 §3.3 (permission catalogue → `role.permissions` seed, ADR-016 OQ-13), §4.4

## Acceptance criteria
- [ ] `0003` creates the six tables as in SPEC-001 §4.3 and adds the deferred FK `setting.updated_by → app_user` (the column exists since `0001`). `auth_identity` is created because SPEC-001 §9 lists it; it is unused until M4 (OQ-M1-11).
- [ ] Seeds `role` rows `viewer`, `operator`, `admin` with `permissions` equal to the SPEC-005 §3.3 matrix (the equality test against `x-onm-permission-catalogue` is delivered by CARD-M1-28).
- [ ] Store packages: users (CRUD, soft delete, case-insensitive username, failed-login counters), user-role assignment, sessions (create, touch with at most one write per minute, revoke one/all, list, expired-cleanup), API tokens (create storing only the SHA-256 hash, lookup by hash, revoke, list, `last_used_at`/`last_used_ip` updated at most once per minute). No function returns `password_hash` or `token_hash` outside the store boundary types used by the auth services.
- [ ] Session id and token are stored as hashes only; unit tests assert no column or log line contains a plaintext canary (SEC-004, SEC-006).
- [ ] Integration tests: partial uniques after soft delete (AC-4), cascade of sessions on user delete, role seed idempotent re-apply. Snapshots committed for all six tables.
- [ ] `go test -tags integration ./internal/auth/store/...`. PR cites SEC-002, SEC-004, SEC-006 and is labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-14.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-002
- SEC-004
- SEC-006

## Out of scope
- Password hashing, session and token services (CARD-M1-21, -25, -26).
- FK from `app_user.mfa_vault_entry_id` to `vault_entry` (added by CARD-M1-15 in `0005`).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): revoke `onm_readonly` access to password, token, session-hash and ciphertext columns.
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): amend the `setting` snapshot for the new foreign key (`make db-schema-snapshot TABLE=setting AMEND=app_user`).
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): grant `DELETE` to `onm_maint` on retention tables, in this card's migration.
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74): the settings integration tests drop any foreign key on `onm.setting` in their private database.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
