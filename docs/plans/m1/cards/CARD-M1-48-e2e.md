# CARD-M1-48: End-to-end test: compose up → setup → login → empty inventory

- **Spec:** M1 exit criteria; SPEC-004 §8 (E2E)
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-48-e2e`
- **Depends on:** [CARD-M1-33](CARD-M1-33-h-setup.md), [CARD-M1-34](CARD-M1-34-h-auth.md), [CARD-M1-43](CARD-M1-43-ui-auth.md), [CARD-M1-44](CARD-M1-44-ui-inventory.md), [CARD-M1-46](CARD-M1-46-compose.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 7
- **Labels:** `gate:G0` `milestone:M1` `wave:7` `area:test` `size:M`

## Goal
Automate the M1 exit demo against the real image.

## Owned paths (may modify only these)
- `test/e2e/`
- `make/e2e.mk`
- `.github/workflows/ci-e2e.yml`
- `docs/change-management/unreleased/CARD-M1-48.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- M1 exit criteria (ROADMAP)
- SPEC-004 §8 (E2E list), SEC-004, SEC-005
- CARD-M1-46 (compose)

## Acceptance criteria
- [ ] Playwright (Apache-2.0) test brings up the Compose stack, reads the setup token from the container log, completes setup in the UI, logs in, sees the empty inventory page in English, switches to Vietnamese, logs out; a protected API request without credentials returns 401 and a cookie `POST` without `X-ONM-Request` returns `403 csrf-check-failed`.
- [ ] Session expiry: with a short test timeout setting the session is rejected after idle time and the UI returns to `/login` (SEC-004).
- [ ] Runs in `ci-e2e.yml` on every pull request with traces uploaded on failure; stack runs with outbound traffic blocked (documents that M1 works without Internet, PRD §6, SEC-064).
- [ ] Flake budget: three consecutive green runs recorded in the PR.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-48.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-004
- SEC-005
- SEC-064

## Out of scope
- XSS-inert rendering with simulator data, discovery E2E (M2).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
