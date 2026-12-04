# CARD-M1-16: Settings service and registry

- **Spec:** SPEC-001 §4.1 `setting`; SPEC-005 settings operations
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-16-settings`
- **Depends on:** [CARD-M1-04](CARD-M1-04-db-migrate.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 2
- **Labels:** `gate:G0` `milestone:M1` `wave:2` `area:platform` `size:S`

## Goal
A typed settings registry over the `setting` table that other modules register their keys with.

## Owned paths (may modify only these)
- `internal/platform/settings/`
- `docs/change-management/unreleased/CARD-M1-16.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §4.1 (`setting`), §3.7 (retention keys)
- SPEC-005 §4.4 (`Setting`), D29, OQ-4, OQ-5
- SPEC-004 SEC-004 (session timeouts), SEC-064

## Acceptance criteria
- [ ] `settings.Register(Key{Name, Schema, Default, Writable, Internal})` — modules register keys in their own files; the service validates values against the schema and exposes `Get/Set/List`; `Internal` keys (for example `instance.id`, `setup.completed`, `setup.token_hash`) never appear in API lists and cannot be written through the API.
- [ ] Initial keys registered by this card: `auth.viewer_export` (bool, default false), `auth.session.idle_minutes` (default 30), `auth.session.absolute_hours` (default 12) with bounds proposed in OQ-M1-10, `retention.audit_months` (default 13, minimum 13 — SPEC-001 §3.7), `telemetry.update_check` (default false, SEC-064), internal `instance.id` (generated once), `setup.completed`, `setup.token_hash`.
- [ ] Writes record `updated_by` and call an `AuditSink` (action `settings.changed`, per `api/openapi.yaml`, before/after summary without secrets); in-process cache with change notification.
- [ ] Unit and integration tests: validation errors, defaults, internal keys hidden, `instance.id` stable across restarts. `go test -tags integration ./internal/platform/settings/...`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-16.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-040
- SEC-064

## Out of scope
- HTTP handlers (CARD-M1-37).
- Keys for M2+ features (their cards register them).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
