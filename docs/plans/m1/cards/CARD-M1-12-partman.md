# CARD-M1-12: Partition manager

- **Spec:** SPEC-001 §9 CARD-M1-DB-02
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-12-partman`
- **Depends on:** [CARD-M1-04](CARD-M1-04-db-migrate.md), [CARD-M1-17](CARD-M1-17-metrics.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 2 · **on the critical path**
- **Labels:** `gate:G0` `milestone:M1` `wave:2` `area:db` `size:M` `critical-path`

## Goal
Create and drop time partitions for partitioned parents (audit, change_record in M1; observations and metrics later) safely and idempotently.

## Owned paths (may modify only these)
- `internal/platform/partman/`
- `docs/change-management/unreleased/CARD-M1-12.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §3.8 (partition management), §3.7 (retention), §4.18 rule 5, §6.4 (metric names), §7 AC-6
- SPEC-004 SEC-041 (partition drop runs as `onm_maint`)

## Acceptance criteria
- [ ] API: `Register(parent, Strategy{Daily|Monthly}, Ahead, Retention, SafeToDrop)`, `EnsurePartitions(ctx, now)`, `DropExpired(ctx, now)`; runs through the `onm_maint` pool; concurrency-safe via advisory lock; idempotent across two concurrent instances (AC-6).
- [ ] Daily partitions 3 days ahead, monthly 2 months ahead; names `<parent>_pYYYYMMDD` / `_pYYYYMM`; no default partition (SPEC-001 §10 risk).
- [ ] `SafeToDrop` callback lets a parent veto a drop (watermark rule; audit anchor in CARD-M1-22 uses it).
- [ ] Metrics through `internal/platform/metrics`: `onm_partition_count{parent}`, `onm_partition_drop_total{parent}`; a start-up check function reports missing future partitions.
- [ ] Tests with a fake clock across month ends, leap day and DST in a non-UTC site timezone; two concurrent `EnsurePartitions` produce one set of partitions; a drop of a non-expired partition is refused. `go test -tags integration ./internal/platform/partman/...`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-12.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-041

## Out of scope
- Retention for non-partitioned tables (M2 CARD-M2-DB-18).
- Metric rollups (M3).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
