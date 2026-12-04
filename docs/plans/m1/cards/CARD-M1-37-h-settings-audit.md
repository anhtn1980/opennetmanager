# CARD-M1-37: Handlers: settings and audit records (read)

- **Spec:** SPEC-005 §9 CARD-M1-API-06
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-37-h-settings-audit`
- **Depends on:** [CARD-M1-29](CARD-M1-29-authn.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 6
- **Labels:** `gate:G0` `milestone:M1` `wave:6` `area:api` `size:S`

## Goal
Read and update settings; read audit records.

## Owned paths (may modify only these)
- `internal/api/handlers/settings/`
- `internal/api/handlers/audit/`
- `internal/app/mount_settings.go`
- `internal/app/mount_audit.go`
- `docs/change-management/unreleased/CARD-M1-37.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- api/openapi.yaml tags `settings`, `audit`
- SPEC-005 §4.4 (`Setting`, `AuditRecord`), OQ-4
- SPEC-001 §4.3 (`audit_record`)

## Acceptance criteria
- [ ] `listSettings`/`getSetting` (operator+) and `updateSetting` (admin) work on registered non-internal keys with schema validation errors as `422 validation-failed`; internal keys are invisible and unwritable.
- [ ] `listAuditRecords`/`getAuditRecord` (admin) with the documented filters and keyset pagination; `hash`/`prev_hash` are returned hex-encoded; no write path exists.
- [ ] Setting updates are audited (`settings.changed`, per `api/openapi.yaml`).
- [ ] Vertical tests via `apptest`; role matrix covered by CARD-M1-40. `go test ./internal/api/handlers/settings/... ./internal/api/handlers/audit/...`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-37.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-040

## OpenAPI operations implemented (5)
- `listSettings`
- `getSetting`
- `updateSetting`
- `listAuditRecords`
- `getAuditRecord`

## Out of scope
- Audit export (M2), forwarding (M5).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#76](https://github.com/anhtn1980/opennetmanager/pull/76) finding 8: the validator lets a weak or stale `If-Match` through; each handler must call `CheckIfMatch`, and nothing enforces the call. Test it for `updateSetting`.
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74): use `Get`/`List`/`Set` (`Set` accepts preconditions); errors are `ErrUnknownKey`, `ErrReadOnly` and `ErrInvalidValue` (`*ValidationError`).
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) finding 6: there is no per-key step-up attribute; no M1 key needs it, M2 safety-limit keys will.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
