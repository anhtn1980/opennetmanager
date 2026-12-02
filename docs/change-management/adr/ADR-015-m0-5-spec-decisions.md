# ADR-015: M0.5 spec decisions (G1 approval of SPEC-001…004)

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
SPEC-001 (data model v2), SPEC-002 (identity reconciliation), SPEC-003 (plugin protocol v0) and SPEC-004 (threat model) were written in parallel, then cross-reviewed. The cross-review produced 16 canonical alignment rules (C1–C16) and a set of owner decisions. The owner approved all four specs at gate G1 and accepted the recommended defaults on 2026-12-02. The specs were merged to `main` (PRs #2–#5).

## Decision

### Owner decisions (A–F)
| ID | Decision | Affects |
|---|---|---|
| A | **Plugin isolation (C6).** SNMP discovery and polling are built into the core in M2–M3. The plugin host arrives in M4. Plugins run in a separate `onm-plugins` container: own non-root UID, no Linux capabilities, scrubbed environment, no network route to PostgreSQL. The gRPC Unix socket sits on a shared volume (dirs 2750 / sockets 0660, `onm-ipc` group containing only the core UID). Every call carries a per-start session token and is checked with an SO_PEERCRED core-UID check. | ADR-005, ADR-009, SPEC-003, SPEC-004 |
| B | **Identity review roles.** Operator and admin may accept or reject identity candidates. Split, undo, pin and ambiguity changes are admin-only. All of these are audited. | ADR-008, SPEC-002 |
| C | **No automatic merge of two first-party devices in v1.** Such cases always open an identity candidate for review. | ADR-013, SPEC-002 |
| D | **Metric rollups.** Raw data is kept 30 days, hourly rollups 90 days and daily rollups 13 months. | PRD §4, SPEC-001 |
| E | **Master key** loads from a file or Docker secret only (mode 0400). Environment-variable loading is dev-only, with a loud warning. | ADR-008, SPEC-004 SEC-013 |
| F | Every other recommendation in the open-question sections of the four specs is accepted. Key items: own `job_run` queue, no River (SPEC-001 OQ-4); identity thresholds `T_ATTACH=80`, `T_REVIEW=40`, `MARGIN=20` (SPEC-002); `buf` toolchain, CPython bundled for Python plugins, Ed25519 detached signatures, core-side config redaction, per-device concurrency of 1 (SPEC-003 Q1–Q8); MFA mandatory for admin from M3, an `export` permission, webhooks to private ranges blocked by default with an allow-list, scope /20 and 200 pps defaults, host networking as an opt-in profile only, audit hash chain from M1, SNMPv2c allowed per scope with opt-in and a warning, unsigned plugins after M5 only with an audited per-plugin override (SPEC-004 Q3–Q10). | ADR-004, ADR-005, ADR-008, ADR-009 |

### Retention additions
Observations are kept 14 days (configurable 7–30), identity decisions 90 days, identity operations 13 months and audit 13 months (always ≥ 1 year).

### Canonical cross-spec rules
C1–C16 as recorded in the specs, for example identifier catalogue = SPEC-002 K1–K11, observation grouping at ingest, `clients.read`, confidence `0..1`, VRF `'global'`, and the reconciler draining `pending` observations under a per-site lock. The specs are the source of truth for the details.

### Still open (deliberately deferred)
- SPEC-001 A-8: one L2 domain per site. Revisit during M2 topology work.
- SPEC-004 Q11: enabling GitHub private vulnerability reporting is a repository setting that the owner switches on in GitHub.

## Consequences
The M1 and M2 task cards can be derived directly from the specs. The plugin host, SDKs and container split land in M4, not M2. The protocol is therefore first exercised end to end in M4 (SPEC-003 R1), and the built-in SNMP collector must emit the same `Identifier`/observation shapes.

## Follow-up actions
SPEC-005 (OpenAPI v0) must follow SPEC-001…004, including the identity review endpoints, the export permission and SSE events. After that, create the M1 task cards.
