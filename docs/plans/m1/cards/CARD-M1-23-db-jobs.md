# CARD-M1-23: Job queue: migration 0006, enqueue/dequeue/lease/retry, run retention

- **Spec:** SPEC-001 §9 CARD-M1-DB-07
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-23-db-jobs`
- **Depends on:** [CARD-M1-14](CARD-M1-14-db-auth.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 4
- **Labels:** `gate:G1` `milestone:M1` `wave:4` `area:db` `size:M`

## Goal
The PostgreSQL job and job-run tables and the queue operations M2 discovery will use.

## Owned paths (may modify only these)
- `internal/platform/db/migrations/0006_scheduler_jobs.sql`
- `internal/platform/db/schema/job.json`
- `internal/platform/db/schema/job_run.json`
- `internal/scheduler/`
- `docs/change-management/unreleased/CARD-M1-23.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §4.5 (`job`, `job_run` incl. `cancel_requested_at`), §3.6 (job model, ADR-004), §3.7, §8 (dequeue with SKIP LOCKED)
- SPEC-004 SEC-033 (cancel within 5 s), SEC-024
- ADR-004
- SPEC-005 §4.4 (Job, JobRun)

## Acceptance criteria
- [ ] `0006` creates `job` and `job_run` exactly as SPEC-001 §4.5 including the `kind` and `status` CHECKs, the dequeue, lease, job and finished indexes, and the dedupe partial unique index.
- [ ] Repository and service in `internal/scheduler`: enqueue with dedupe key, dequeue with `FOR UPDATE SKIP LOCKED`, lease heartbeat and expiry re-queue, retry with attempt limit, finish with status, request-cancel (`cancel_requested_at`) and `IsCancelRequested`, retention delete of finished runs (batched).
- [ ] Job payloads reference credentials by id only (no secrets) and `error` is truncated to 4000 characters and redacted (SEC-024).
- [ ] Tests: 8 concurrent workers never execute a run twice; lease expiry returns the run to `queued`; dedupe prevents two concurrent runs; cancel flag visible to a worker within one poll. `go test -tags integration ./internal/scheduler/...`.
- [ ] No worker loop and no cron evaluation in M1 (M2 scheduler card).
- [ ] Snapshots for both tables; migration PR labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-23.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-033
- SEC-024

## Out of scope
- Scheduler loop, cron, discovery job kinds behaviour (M2).
- HTTP layer (CARD-M1-38).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): grant `DELETE` to `onm_maint` on retention tables, in this card's migration.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
