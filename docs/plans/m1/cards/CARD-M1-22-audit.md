# CARD-M1-22: Audit log: migration 0004, hash chain, writer, verify command

- **Spec:** SPEC-001 §9 CARD-M1-DB-05; SPEC-004 §9 SEC-C4
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-22-audit`
- **Depends on:** [CARD-M1-10](CARD-M1-10-logging-redact.md), [CARD-M1-12](CARD-M1-12-partman.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 3 · **on the critical path**
- **Labels:** `gate:G1` `milestone:M1` `wave:3` `area:security` `size:M` `critical-path`

## Goal
Append-only, hash-chained audit records with a writer that redacts secrets and a `verify` command.

## Owned paths (may modify only these)
- `internal/platform/db/migrations/0004_audit_init.sql`
- `internal/platform/db/schema/audit_record.json`
- `internal/audit/`
- `cmd/onm-server/cmd_audit.go`
- `docs/change-management/unreleased/CARD-M1-22.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §4.3 (`audit_record`, hash chain, grants, anchor), §3.7, §7 AC-8, AC-16
- SPEC-004 SEC-040, SEC-041, SEC-042, SEC-044, SPEC-004 §6 (hash-chain overhead <= 5 %)
- ADR-008 amendment

## Acceptance criteria
- [ ] `0004` creates `audit_record` partitioned monthly by `occurred_at` (parent only; partitions come from `partman`, registered by this card), sequence `audit_record_seq`, the CHECK `prev_hash IS NOT NULL OR action = 'audit.genesis'`, the listed indexes, and `REVOKE UPDATE, DELETE, TRUNCATE` from `onm_app` (AC-8).
- [ ] `audit.Writer.Write(ctx, Record)`: serialises appends with `pg_advisory_xact_lock`, assigns `seq`, `prev_hash` and `hash = SHA-256(prev_hash ‖ canonical(record))`, writes the genesis record on first use, passes `details` through `internal/redact`, and supports batched writes for system actions. Records carry actor (user/api_token/system), source IP, action, target, outcome and correlation id (SEC-040).
- [ ] Retention anchor: before a partition drop, `audit.Anchor` writes an `audit.anchor` record with the last hash of the dropped range and registers `SafeToDrop` with `partman` so the chain still verifies afterwards (SEC-042). Retention purge runs as `onm_maint` and is itself audited.
- [ ] `onm-server audit verify` walks the chain from the oldest anchor, prints the first break, exits non-zero on tampering, and updates the gauge `onm_audit_chain_status`.
- [ ] Tests: `onm_app` cannot UPDATE/DELETE/TRUNCATE (AC-8); concurrent writers produce a gap-free chain (AC-16); an edited row is detected; verification passes after a partition drop with an anchor; no canary secret reaches `details`; hash-chain overhead <= 5 % of insert time (benchmark in the PR). `go test -tags integration ./internal/audit/...`.
- [ ] Exposes a small `audit.Sink` interface that vault, settings and handlers use; those packages depend on the interface, wiring binds it.
- [ ] PR cites SEC-040, SEC-041, SEC-042 and is labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-22.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-040
- SEC-041
- SEC-042
- SEC-044

## Out of scope
- External audit forwarding (M5).
- Audit read API (CARD-M1-37).
- Security notifications (M3).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): revoke `UPDATE, DELETE, TRUNCATE` on the audit parent from `onm_app`; test that partition names cannot be updated or deleted by `onm_app`; create audit partitions only on the maintenance pool; grant sequence usage if the anchor is written there.
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): one `ALTER TABLE ... OWNER TO onm_maint` line per partitioned parent.
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): grant `DELETE` to `onm_maint` on any table of this card that is purged by `DELETE` (`onm_maint` has default `SELECT` only).
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) re-review A: the writer must also write through a caller's transaction, because `settings.AuditSink.SettingChanged(ctx, tx, event)` passes the transaction of the change (the adapter is bound in CARD-M1-30). This includes the first-use genesis record, with a transaction-scoped append lock (`pg_advisory_xact_lock`) that is then held until that transaction commits. Actor type, source IP and correlation id come from `ctx`.
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) re-review B: the writer must handle `seq` gaps. SPEC-001 §4.3 takes `seq` from sequence `audit_record_seq` and also calls the chain gap-free, but a sequence value is not returned on rollback. Either derive `seq` from the previous row under the lock, or the spec and verifier tolerate gaps; if the spec must change, the Architect decides first.
- [#72](https://github.com/anhtn1980/opennetmanager/pull/72) finding 1: very large `Retention` values (for example `Months: math.MaxInt`) wrap and report the current partition as expired. Bound them in `Register` and/or never expire a partition that ends after `now`.
- [#72](https://github.com/anhtn1980/opennetmanager/pull/72) finding 2: retention is fixed at `Register` and a parent cannot be registered twice, while SPEC-001 §3.7 keeps retention in `setting`. A raised `retention.*` value has no effect until restart, so partitions inside the new retention would still be dropped.
- Findings of [#72](https://github.com/anhtn1980/opennetmanager/pull/72) that need a change in `internal/platform/partman/` are outside this card's owned paths; the Planner assigns that change before CARD-M1-22 and CARD-M1-31.
- [#72](https://github.com/anhtn1980/opennetmanager/pull/72) finding 4: `SafeToDrop` does not freeze the partition. Every append takes the audit advisory lock, the anchor writer takes it too, and no append transaction touches `audit_record` before taking it (otherwise the drop can deadlock). Use the given `tx` for anything touching the parent and raise deferred events outside it (`DropResult.Deferred`).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
