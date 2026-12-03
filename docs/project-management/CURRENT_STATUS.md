# Current Status

**As of:** 2026-12-03
**Phase:** M1 in progress (7 of 50 cards merged)
**Work mode:** Parallel implementation under task cards
**Repository:** `anhtn1980/opennetmanager`

## Completed
- M1 cards 01 (repo skeleton), 02 (CI), 04 (PostgreSQL migrations, ADR-018), 05 (OpenAPI toolchain), 09 (config), 10 (logging and redaction) and 17 (metrics) merged on 2026-12-03.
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
- CI on `main` at 858ccd3: `ci-go`, `ci-integration` and `ci-api` succeeded (2026-12-03).
- PR #67 integration job: 26 integration tests ran and passed against PostgreSQL (Reviewer report).
- Not run yet: vulnerability and licence scans (CARD-M1-07), `buf` on the protos (CARD-M1-06).

## Not yet implemented
Authentication, API server, vault, audit, web UI, collectors and deployment are not implemented; there is no runnable server beyond `version` and `migrate`.

## Current instruction
Continue M1: see [NEXT_ACTIONS.md](NEXT_ACTIONS.md).
