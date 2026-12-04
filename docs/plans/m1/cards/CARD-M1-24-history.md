# CARD-M1-24: Change history: migration 0007 and history recorder

- **Spec:** SPEC-001 §9 CARD-M1-DB-08
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-24-history`
- **Depends on:** [CARD-M1-12](CARD-M1-12-partman.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 3
- **Labels:** `gate:G1` `milestone:M1` `wave:3` `area:db` `size:S`

## Goal
The partitioned `change_record` table and the recorder that repositories call inside their own transaction.

## Owned paths (may modify only these)
- `internal/platform/db/migrations/0007_history_change_record.sql`
- `internal/platform/db/schema/change_record.json`
- `internal/history/`
- `docs/change-management/unreleased/CARD-M1-24.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §4.16 (`change_record`), §3.5 (provenance and history), §7 AC-10
- SPEC-005 §4.4 (ChangeRecord)

## Acceptance criteria
- [ ] `0007` creates `change_record` partitioned monthly by `changed_at` (parent only) with the columns and indexes of SPEC-001 §4.16; registered with `partman` (13-month retention).
- [ ] `history.Recorder.Record(ctx, tx, Change)` writes in the caller's transaction; a rolled-back transaction leaves no record (AC-10 mechanism); value redaction hook for secret-looking keys.
- [ ] Tests with a fake entity: exactly one record per change; rollback leaves none; partition routing across a month boundary. `go test -tags integration ./internal/history/...`.
- [ ] Nothing in M1 calls the recorder from production code; M2 inventory cards use it.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-24.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- none directly (still subject to SEC-088 review if it touches a G1 area)

## Out of scope
- Entity-specific diffing (M2).
- API (M2 CARD-M2-API-16).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): one `ALTER TABLE ... OWNER TO onm_maint` line per partitioned parent.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
