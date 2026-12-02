# CARD-M1-32: Handlers: system (health, readiness, system info)

- **Spec:** SPEC-005 §9 CARD-M1-API-04 (system part)
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-32-h-system`
- **Depends on:** [CARD-M1-30](CARD-M1-30-app-wiring.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 5
- **Labels:** `gate:G0` `milestone:M1` `wave:5` `area:api` `size:S`

## Goal
Implement the three system operations on top of the wiring registries.

## Owned paths (may modify only these)
- `internal/api/handlers/system/`
- `internal/app/mount_system.go`
- `docs/change-management/unreleased/CARD-M1-32.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- api/openapi.yaml tag `system`
- SPEC-005 §4.4 (Health, Readiness, SystemInfo)
- SPEC-004 SEC-001, SEC-016 (fingerprint)

## Acceptance criteria
- [ ] `getHealth` is liveness only: `200 {"status":"ok"}` without version or detail, no authentication (SEC-001). `getReadiness` returns the registered start-up checks without internal detail to unauthenticated callers and `503 service-unavailable` when one fails.
- [ ] `getSystemInfo` (permission `self`) returns version, API version, `instance_id` (internal setting), `tls_certificate_sha256` (from the HTTP server) and feature flags.
- [ ] Response bodies validate against the spec (response validation on in tests).
- [ ] `go test ./internal/api/handlers/system/...` using `apptest`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-32.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-001
- SEC-016

## OpenAPI operations implemented (3)
- `getHealth`
- `getReadiness`
- `getSystemInfo`

## Out of scope
- `/metrics` (management listener, CARD-M1-17).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
