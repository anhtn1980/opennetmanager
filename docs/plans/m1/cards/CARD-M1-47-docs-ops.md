# CARD-M1-47: Install guide and backup/restore runbook (draft) with restore smoke test

- **Spec:** ADR-009 consequences; SPEC-004 SEC-014, SEC-066; SPEC-001 §5
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-47-docs-ops`
- **Depends on:** [CARD-M1-46](CARD-M1-46-compose.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 7
- **Labels:** `gate:G0` `milestone:M1` `wave:7` `area:docs` `size:M`

## Goal
Operators can install, back up and restore; the runbook commands are executed in CI so the draft is not fiction.

## Owned paths (may modify only these)
- `docs/guides/INSTALL.md`
- `docs/runbooks/BACKUP_RESTORE.md`
- `docs/runbooks/MASTER_KEY.md`
- `deploy/test/`
- `make/runbook.mk`
- `.github/workflows/ci-runbook.yml`
- `docs/change-management/unreleased/CARD-M1-47.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 SEC-014, SEC-066, SEC-013
- SPEC-001 §5 (backup: restore must verify that the vault decrypts)
- ADR-008 consequences, ADR-009 consequences
- CARD-M1-46 (compose), CARD-M1-15 (`vault verify`)

## Acceptance criteria
- [ ] `INSTALL.md`: requirements (Linux amd64/arm64, 4 vCPU/8 GB for tier S), `docker compose up` steps, where the setup token and TLS fingerprint appear, first login, replacing the self-signed certificate, upgrade note (forward-only migrations), uninstall; Vietnamese summary section.
- [ ] `BACKUP_RESTORE.md` (status: draft, tooling arrives in M5): `pg_dump` custom-format backup, **separate** master-key backup stored apart and never on the same share, file modes 0600, encryption of the archive with a passphrase distinct from the master key (SEC-066), restore procedure, post-restore verification (`onm-server vault verify`, `onm-server audit verify`, login check), and what is lost if the key is lost.
- [ ] `MASTER_KEY.md`: rotation and loss procedure design based on `key_id` (SEC-014: M1 design, tooling M5), clearly marked "not yet automated".
- [ ] `deploy/test/restore-smoke.sh`: executes the documented backup and restore against a Compose stack with synthetic data (one vault entry created through the test hook, one user, audit records), then asserts `vault verify` and `audit verify` pass and that restoring with a wrong master key makes `vault verify` fail. Run by `ci-runbook.yml` on every pull request.
- [ ] Every command in the runbooks is copy-pasteable and was executed by the smoke test (the PR shows the log). Nothing claims tooling that does not exist.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-47.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-014
- SEC-066

## Out of scope
- Backup/restore tooling and encrypted archive command (M5).
- README quick start (Reporter).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): document the production downgrade refusal (a binary that lacks an applied migration does not start).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
