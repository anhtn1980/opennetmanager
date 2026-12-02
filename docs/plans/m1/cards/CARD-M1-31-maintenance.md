# CARD-M1-31: Maintenance loop: partitions, expiry cleanup

- **Spec:** SPEC-001 §3.8, §4.1, §3.7 (maintenance)
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-31-maintenance`
- **Depends on:** [CARD-M1-14](CARD-M1-14-db-auth.md), [CARD-M1-20](CARD-M1-20-api-idempotency.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 6
- **Labels:** `gate:G0` `milestone:M1` `wave:6` `area:platform` `size:S`

## Goal
Run the periodic housekeeping M1 needs without a job scheduler: partition creation, expired sessions and idempotency rows.

## Owned paths (may modify only these)
- `internal/platform/maintenance/`
- `internal/app/background_maintenance.go`
- `docs/change-management/unreleased/CARD-M1-31.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §3.7, §3.8, §4.1 (`api_idempotency`), §4.3 (`user_session` expiry + 7 days)
- SPEC-005 §4.4

## Acceptance criteria
- [ ] An in-process ticker (hourly, plus once at start-up) calls `partman.EnsurePartitions`, `idempotency.DeleteExpired`, session cleanup (expired + 7 days) and refreshes the partition gauges; each task runs under an advisory lock so two instances never overlap and logs duration and rows affected (OQ-M1-16: the `maintenance.*` job kinds arrive with the M2 scheduler).
- [ ] Registered through `app.RegisterBackground` in `internal/app/background_maintenance.go`; a failure in one task never stops the others and is counted in `onm_maintenance_failures_total{task}`.
- [ ] Start-up check fails readiness when the next 3 daily or 2 monthly partitions are missing.
- [ ] Tests with a fake clock and two instances. `go test -tags integration ./internal/platform/maintenance/...`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-31.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- none directly (still subject to SEC-088 review if it touches a G1 area)

## Out of scope
- Retention of non-partitioned tables (M2).
- Job-queue based maintenance (M2).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
