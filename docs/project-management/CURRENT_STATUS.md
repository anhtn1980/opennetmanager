# Current Status

**As of:** 2026-12-02
**Phase:** M0.5 complete — ready to plan M1
**Work mode:** Specs; no implementation yet
**Repository:** `anhtn1980/opennetmanager`

## Completed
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
Create the M1 task cards (Planner role) from SPEC-001…005, then start M1 implementation in parallel under the file-ownership rules.
