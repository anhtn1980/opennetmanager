# CARD-M1-13: Sites, locations, collectors: migration 0002, stores and services

- **Spec:** SPEC-001 §9 CARD-M1-DB-03
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-13-db-site`
- **Depends on:** [CARD-M1-04](CARD-M1-04-db-migrate.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 2
- **Labels:** `gate:G1` `milestone:M1` `wave:2` `area:db` `size:S`

## Goal
Create the site, location and collector tables with the seed (site #1, built-in collector #1) and their repositories.

## Owned paths (may modify only these)
- `internal/platform/db/migrations/0002_inventory_sites.sql`
- `internal/platform/db/schema/site.json`
- `internal/platform/db/schema/location.json`
- `internal/platform/db/schema/collector.json`
- `internal/inventory/site*.go`
- `internal/inventory/store/site*.go`
- `internal/collector/`
- `docs/change-management/unreleased/CARD-M1-13.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §4.2 (site, location, collector), §3.3, §3.4, §4.18, §7 AC-4, AC-9
- ADR-012
- SPEC-005 §4.4 (Site, Location mapping), D3 and OQ-14 (single-site guard is enforced in the API card)

## Acceptance criteria
- [ ] `0002` creates `site`, `location`, `collector` exactly as SPEC-001 §4.2 (no `collector_enrollment`, M5), with partial unique indexes allowing re-creation after soft delete (AC-4), `COMMENT ON` for tables and non-obvious columns, and idempotent seeds: site #1 and built-in collector #1 (`kind=builtin`, `num=1`).
- [ ] Repositories and a service in the `inventory` root package (`site*.go`) cover list/get/create/update/soft-delete of sites and locations; location tree checks same-site parent and rejects cycles (AC-9 for location→site).
- [ ] Optimistic concurrency uses `row_version`/`updated_at` as defined in SPEC-001 §3.2 so the API can build ETags.
- [ ] Schema snapshots committed for the three tables; `go test -tags integration ./internal/inventory/... ./internal/collector/...` and the snapshot test pass.
- [ ] PR description cites the migration number `0002` and is labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-13.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- none directly (still subject to SEC-088 review if it touches a G1 area)

## Out of scope
- Single-site guard and HTTP layer (CARD-M1-38).
- `collector_enrollment` (M5).
- Device and interface tables (M2).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
