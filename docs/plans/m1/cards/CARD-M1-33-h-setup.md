# CARD-M1-33: Handlers: first-run setup

- **Spec:** SPEC-005 §9 CARD-M1-API-04 (setup part)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-33-h-setup`
- **Depends on:** [CARD-M1-30](CARD-M1-30-app-wiring.md), [CARD-M1-27](CARD-M1-27-auth-setup.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 5
- **Labels:** `gate:G1` `milestone:M1` `wave:5` `area:api` `size:S`

## Goal
Expose the setup status and completion operations.

## Owned paths (may modify only these)
- `internal/api/handlers/setup/`
- `internal/app/mount_setup.go`
- `docs/change-management/unreleased/CARD-M1-33.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- api/openapi.yaml tag `setup`
- SPEC-005 §4.4 (`SetupStatus`, `SetupRequest`)
- SPEC-004 SEC-007, SEC-003

## Acceptance criteria
- [ ] `getSetupStatus` returns `setup_required` without revealing anything else; `completeSetup` maps `internal/auth/setup` results to `201` / `403 setup-token-invalid` / `410 setup-completed` and audits the outcome (`setup.completed`, `setup.failed`) (SEC-007, SEC-040).
- [ ] The setup token field is `writeOnly`; the response never echoes the password or token (SEC-023).
- [ ] Failed attempts are rate-throttled through the auth throttle.
- [ ] Vertical test via `apptest`: fresh DB → status → complete → status → complete again is `410`. `go test ./internal/api/handlers/setup/...`. PR cites SEC-007, SEC-023; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-33.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-007
- SEC-023
- SEC-040

## OpenAPI operations implemented (2)
- `getSetupStatus`
- `completeSetup`

## Out of scope
- Setup UI (CARD-M1-43).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
