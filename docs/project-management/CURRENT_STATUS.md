# Current Status

**As of:** 2026-12-04
**Phase:** M1 in progress (13 of 50 cards merged)
**Work mode:** Parallel implementation under task cards
**Repository:** `anhtn1980/opennetmanager`

## Completed
- M1 cards merged: 01 (repo skeleton), 02 (CI), 04 (PostgreSQL migrations, ADR-018), 05 (OpenAPI toolchain), 09 (config), 10 (logging and redaction) and 17 (metrics) on 2026-12-03; 07 (supply-chain CI), 08 (web scaffold), 12 (partition manager), 16 (settings), 18 (HTTP server) and 19 (API HTTP helpers) on 2026-12-03/04 (PRs #72–#77).
- Dependencies with known advisories upgraded (PR #79).
- Owner approvals of 2026-12-03/04 recorded in [ADR-019](../change-management/adr/ADR-019-m1-wave2-approvals.md).
- M1 plan merged (PR #9): 50 cards, 9 waves, 25 G0 and 25 G1 as planned; 50 GitHub issues (#10–#59) and 28 labels created; ADR-017 accepted.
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
- CI on `main` at de53ed7 (2026-12-04): the workflows `ci-go`, `ci-integration`, `ci-api`, `ci-web` and `ci-security` succeeded. Check runs, all successful: `api`, `go-build`, `go-integration`, `go-lint`, `go-test`, `security-licenses`, `security-policy`, `security-secrets`, `security-vuln`, `web`.
- PR #77 head 815287e (Reviewer report): `security-vuln` 1 finding, the excepted `faker`, 0 failing; `security-licenses` 273 records, 0 failing; `security-secrets` no leaks in 74 commits and the files of HEAD.
- PR #79 integration job (Reviewer report): PostgreSQL 16 containers started; the verbose database run shows 78 passes, no skip or failure.
- Not run yet: `buf` on the protos (CARD-M1-06); the pre-commit secret-scan hook.

## Known gaps in merged code
- Open Reviewer findings are copied into the task cards ("Notes from reviews and ADRs") and listed in [NEXT_ACTIONS.md](NEXT_ACTIONS.md). The most urgent: very large partition retention values can expire the current partition (PR #72; nothing calls the drop yet).
- Secret scans skip the files on the gitleaks default path allowlist, including lockfiles, `go.mod`/`go.sum` and `.gitleaks.toml` (PR #77, N4).
- `redact.String` misses the forms listed in the PR #63 re-review.

## Not yet implemented
Authentication, vault, audit log, application wiring (no `serve` command: `onm-server` has only `version` and `migrate`), API handlers, UI screens (`web/` is an empty placeholder), collectors, container image and deployment. The HTTP server, API helpers, settings and partition manager exist as packages that the application does not wire yet.

## Current instruction
Continue M1: see [NEXT_ACTIONS.md](NEXT_ACTIONS.md).
