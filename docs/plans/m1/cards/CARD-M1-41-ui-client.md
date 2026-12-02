# CARD-M1-41: UI API client wrapper and mock fixtures

- **Spec:** SPEC-005 §9 CARD-M1-API-08; SPEC-005 §3.8
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-41-ui-client`
- **Depends on:** [CARD-M1-05](CARD-M1-05-api-toolchain.md), [CARD-M1-08](CARD-M1-08-web-scaffold.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 2
- **Labels:** `gate:G0` `milestone:M1` `wave:2` `area:web` `size:M`

## Goal
The thin hand-written layer over the generated types that every UI card uses.

## Owned paths (may modify only these)
- `web/src/api/client/`
- `web/src/api/mocks/`
- `docs/change-management/unreleased/CARD-M1-41.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-005 §3.8 (client rules 1–7), D13, D17, D9
- web/src/api/gen/schema.d.ts (generated, read-only)
- api/openapi.yaml

## Acceptance criteria
- [ ] Wrapper around `openapi-fetch`: sends `X-ONM-Request: 1` on non-GET, an `Idempotency-Key` on every POST, `credentials: same-origin`; parses problem+json into a typed `ApiError` (code, status, field errors, correlation id); cursor iterator treating `next_cursor` as opaque; ignores unknown members and enum values; follows `307`.
- [ ] On `403 step-up-required` it calls a registered step-up handler (UI supplies the password prompt), calls `stepUp`, retries once (rule 6).
- [ ] Mock fixtures for the M1 operations (login, me, setup status, system info) usable with Prism and with Vitest (MSW or an in-process fake); no real-looking credentials.
- [ ] Vitest tests cover each rule. `npm test` passes; `npm run typecheck` passes with the generated types. No dependency beyond `openapi-fetch` and a test mock library (permissive licenses).
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-41.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-005
- SEC-020

## Out of scope
- Screens and routing (CARD-M1-42…44).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
