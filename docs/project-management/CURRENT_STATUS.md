# Current Status

**As of:** 2026-12-02
**Phase:** M1 planned — ready to implement (wave 0)
**Work mode:** Specs; no implementation yet
**Repository:** `anhtn1980/opennetmanager`

## Completed
- M1 plan merged (PR #9): 50 cards, 9 waves, 25 G0 and 25 G1; 50 GitHub issues (#10–#59) and 28 labels created; ADR-017 accepted.
- M0 documentation foundation.
- Design review 2026-12, PRD v0.1, ADR-001…015, agent workflow, roadmap v2, Apache-2.0 `LICENSE`/`NOTICE`.
- **Specs approved at G1 (2026-12-02), merged as PRs #2–#5 and #7:**
  - [SPEC-001](../specs/SPEC-001-data-model-v2.md) Data model v2.
  - [SPEC-002](../specs/SPEC-002-identity-reconciliation.md) Identity reconciliation + golden fixtures S01–S17.
  - [SPEC-003](../specs/SPEC-003-plugin-protocol-v0.md) Plugin protocol v0 (`proto/onm/plugin/v1`, `schemas/`).
  - [SPEC-004](../specs/SPEC-004-threat-model.md) Threat model and the SEC-001…090 checklist.
  - [SPEC-005](../specs/SPEC-005-openapi-v0.md) OpenAPI v0 (`api/openapi.yaml`, 121 operations, Spectral ruleset); decisions in [ADR-016](../change-management/adr/ADR-016-spec-005-decisions.md). SPEC-001 revision 3 added the columns the API needs.
- Cross-review of the four specs (16 alignment rules C1–C16) and the owner decisions A–F recorded in [ADR-015](../change-management/adr/ADR-015-m0-5-spec-decisions.md).

## Key decisions from ADR-015
- SNMP stays built-in until M4. From M4, plugins run in a separate `onm-plugins` container with no route to PostgreSQL.
- Identity: no automatic merge of two first-party devices. Operator and admin review candidates; split and undo are admin-only.
- Rollups: hourly for 90 days, daily for 13 months. The master key is read from a file only. The audit log is hash-chained from M1.

## Verification evidence
- SPEC-005 (session report): Redocly, Spectral and swagger-parser pass; the TypeScript client compiles. Go codegen and the Prism mock were not run.
- SPEC-003: `protoc` (libprotoc 35.1) compiled all protos and `jsonschema` validated the schemas and examples (reported by the spec session). `buf lint`/`buf breaking` were not run.
- No CI exists yet; no application tests exist.

## Not yet implemented
No application code, CI, database, plugins or UI.

## Current instruction
Start M1 wave 0 (CARD-M1-01, issue #10), then wave 1 (CARD-M1-02…11 and 17; issues #11–#20 and #26) with 4–6 implementer agents at a time. M1 plan: [M1_PLAN.md](../plans/m1/M1_PLAN.md); decisions: [ADR-017](../change-management/adr/ADR-017-m1-implementation-decisions.md). 50 issues exist (#10–#59, card N = issue #(N+9)).
