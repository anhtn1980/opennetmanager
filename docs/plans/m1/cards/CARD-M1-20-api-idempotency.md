# CARD-M1-20: Idempotency store and middleware (migration 0008)

- **Spec:** SPEC-005 §9 CARD-M1-API-02 (idempotency part); SPEC-001 §4.1 `api_idempotency`
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-20-api-idempotency`
- **Depends on:** [CARD-M1-30](CARD-M1-30-app-wiring.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 5
- **Labels:** `gate:G1` `milestone:M1` `wave:5` `area:api` `size:S`

## Goal
Make POST retries safe: store the first response per principal and key for 24 h and replay it.

## Owned paths (may modify only these)
- `internal/platform/db/migrations/0008_api_idempotency.sql`
- `internal/platform/db/schema/api_idempotency.json`
- `internal/api/idempotency/`
- `internal/app/chain_idempotency.go`
- `docs/change-management/unreleased/CARD-M1-20.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §4.1 (`api_idempotency`), §3.7
- SPEC-005 D13, §3.2
- api/openapi.yaml (`Idempotency-Key` header, problems `idempotency-key-in-use`, `idempotency-key-mismatch`)
- SPEC-004 SEC-023

## Acceptance criteria
- [ ] `0008` (allocated by the Planner, M1_PLAN §2.4) creates `api_idempotency` as in SPEC-001 §4.1 (PK `(principal_key, key)`, `ix_api_idempotency__expires_at`).
- [ ] Middleware semantics exactly per D13: replay with `Idempotent-Replayed: true`; same key different body → `422 idempotency-key-mismatch`; in flight → `409 idempotency-key-in-use`; key length <= 128; scope per principal.
- [ ] **Secrets are never stored:** responses of operations whose schema carries `x-onm-secret-once` (only `createOwnToken`) are excluded from storage until the owner answers OQ-M1-03; a stored body is passed through `internal/redact` and a canary test proves no secret reaches the table (SEC-023, AC-7).
- [ ] Registers its chain slot (after authorisation and validation, before the handler; SPEC-005 §3.2) from `internal/app/chain_idempotency.go` via the wiring registry (CARD-M1-30).
- [ ] Expiry cleanup function `DeleteExpired(ctx, now)` is provided for the maintenance loop (CARD-M1-31).
- [ ] Integration tests with concurrent identical requests (exactly one handler execution). `go test -tags integration ./internal/api/idempotency/...`. Migration PR labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-20.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-023

## Out of scope
- The periodic cleanup schedule (CARD-M1-31).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): grant `DELETE` to `onm_maint` on retention tables, in this card's migration.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
