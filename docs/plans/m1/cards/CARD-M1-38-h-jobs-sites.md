# CARD-M1-38: Handlers: jobs, job runs, sites and locations

- **Spec:** SPEC-005 §9 CARD-M1-API-07
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-38-h-jobs-sites`
- **Depends on:** [CARD-M1-29](CARD-M1-29-authn.md), [CARD-M1-23](CARD-M1-23-db-jobs.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 6
- **Labels:** `gate:G0` `milestone:M1` `wave:6` `area:api` `size:M`

## Goal
Read jobs and runs, cancel a run, manage sites and locations.

## Owned paths (may modify only these)
- `internal/api/handlers/jobs/`
- `internal/api/handlers/sites/`
- `internal/app/mount_jobs.go`
- `internal/app/mount_sites.go`
- `docs/change-management/unreleased/CARD-M1-38.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- api/openapi.yaml tags `jobs`, `sites`
- SPEC-005 §4.4 (`Job`, `JobRun`, `Site`, `Location`), D12, D19, OQ-14
- SPEC-004 SEC-033

## Acceptance criteria
- [ ] `listJobs`, `getJob`, `listJobRuns`, `getJobRun` with cursor pagination and the spec's filters; hidden fields (`lease_*`, `dedupe_key`) never returned.
- [ ] `cancelJobRun` sets `cancel_requested_at`, returns `409 job-not-cancellable` for finished runs, and is audited.
- [ ] `createSite` refuses a second active site (single-site guard, OQ-14 accepted by ADR-016); `deleteSite` needs step-up; sites and locations use ETag/If-Match; `Location.path` is computed; location parent must be in the same site.
- [ ] Vertical tests via `apptest`. `go test ./internal/api/handlers/jobs/... ./internal/api/handlers/sites/...`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-38.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-033
- SEC-040

## OpenAPI operations implemented (15)
- `listJobs`
- `getJob`
- `listJobRuns`
- `getJobRun`
- `cancelJobRun`
- `listSites`
- `createSite`
- `getSite`
- `updateSite`
- `deleteSite`
- `listLocations`
- `createLocation`
- `getLocation`
- `updateLocation`
- `deleteLocation`

## Out of scope
- Discovery job handlers (M2).
- Multi-site (M5).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#76](https://github.com/anhtn1980/opennetmanager/pull/76) finding 8: the validator lets a weak or stale `If-Match` through; each handler must call `CheckIfMatch`, and nothing enforces the call. Test it for `updateSite`, `deleteSite`, `updateLocation` and `deleteLocation`.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
