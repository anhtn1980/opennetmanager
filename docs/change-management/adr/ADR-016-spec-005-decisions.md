# ADR-016: SPEC-005 decisions (OpenAPI v0)

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
SPEC-005 (`api/openapi.yaml`, 121 operations for M1 and M2) was approved at gate G1 on 2026-12-02 and merged in PR #7. Its open questions OQ-1…OQ-16 asked for owner decisions.

## Decision
All recommendations in SPEC-005 §10 are accepted. The ones with lasting consequences:
- **OQ-1** SPEC-001 gets the six columns and one table that the API needs (done in SPEC-001 revision 3): `user_session.step_up_at`, `api_token.last_used_ip`, `job_run.cancel_requested_at`, `discovery_scope.allow_snmp_v2c` / `public_ranges_acknowledged` / `attestation_version`, `identity_operation.reason`, and the `api_idempotency` table.
- **OQ-2, OQ-3** The contract version is 0.x until the first release. Before the first release, breaking changes may stay inside `/api/v1` with G1 approval.
- **OQ-5** Viewers get `export` only when the setting `auth.viewer_export` is on (default off). There is no per-user permission table in v1.
- **OQ-7** Operations that need step-up re-authentication cannot be done with API tokens (`403 step-up-not-available`). This is a deliberate v1 limit. Revisit if integrators need automation of user, scope or credential management.
- **OQ-8, OQ-9** Action paths use `/accept` instead of `:accept`. Reads of a merged device return `307` to the survivor, and writes return `409`.
- **OQ-10** Viewers can read endpoints. Exports still need `export`.
- **OQ-13** The permission catalogue in SPEC-005 §3.3 (including the split `inventory.edit` / `inventory.delete` and `identity.admin`) becomes the code catalogue and the `role.permissions` seed.
- **OQ-14** `POST /sites` refuses a second active site until M5.
- **OQ-6, OQ-11, OQ-12, OQ-15, OQ-16** Accepted as written (UI-only "defer"; synchronous credential test; URN problem types; export metadata in a header; `identity.strong_id_changed` is SSE plus audit only until the `event` table arrives in M3).

## Consequences
M1 and M2 API task cards derive directly from `api/openapi.yaml`. CI enforces the Spectral ruleset, including that every operation declares `x-onm-permission`. Go codegen and the Prism mock were not run during the spec review and belong to the first M1 cards.

## Follow-up actions
Create the M1 task cards (Planner role). Add `buf` and the OpenAPI lint to CI (M1).
