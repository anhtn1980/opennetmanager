# CARD-M1-44: UI: empty inventory page and home

- **Spec:** M1 exit criterion ("see an empty inventory")
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-44-ui-inventory`
- **Depends on:** [CARD-M1-42](CARD-M1-42-ui-shell.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 4
- **Labels:** `gate:G0` `milestone:M1` `wave:4` `area:web` `size:S`

## Goal
The page the M1 exit criterion refers to.

## Owned paths (may modify only these)
- `web/src/features/inventory/`
- `web/src/features/home/`
- `docs/change-management/unreleased/CARD-M1-44.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- M1 exit criteria (ROADMAP)
- SPEC-005 §3.8 (ignore unknown members)
- CARD-M1-42

## Acceptance criteria
- [ ] Route `/inventory` renders an empty state ("No devices yet. Discovery arrives in M2") in EN and VI; the page does not call a device API because `listDevices` is an M2 operation (OQ-M1-01). A typed `useDevices` hook placeholder is **not** added.
- [ ] Home page shows server version and TLS fingerprint from `getSystemInfo` and the logged-in user.
- [ ] Vitest tests for both pages; the page is the default route after login.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-44.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- none directly (still subject to SEC-088 review if it touches a G1 area)

## Out of scope
- Device list and detail (M2).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
