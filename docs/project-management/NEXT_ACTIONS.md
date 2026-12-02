# Next Actions

**Current state: M0.5 — design hardening.** Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md).

## Owner (engineer)
1. Review and accept/reject ADR-007, ADR-012, ADR-013 and ADR-014 (especially the gate matrix in AGENT_WORKFLOW §3).
2. Approve adding the Apache-2.0 `LICENSE` text (G2).

## Agents (Architect role), each as a separate spec PR with `gate:G1`
3. SPEC-001 Data model v2 (`docs/specs/`), covering the entities from Design Review F4, keys, indexes, partitioning and retention.
4. SPEC-002 Identity reconciliation + golden fixtures list (ADR-013).
5. SPEC-003 Plugin protocol v0: `proto/onm/plugin/v1/*.proto` draft + manifest JSON schema (ADR-005).
6. SPEC-004 Threat model and security checklist.
7. SPEC-005 OpenAPI v0 (`api/openapi.yaml`) for M1/M2 resources (depends on 3).

Items 3, 4, 5 and 6 can run in parallel (separate files). Item 7 follows item 3.

## After the M0.5 specs are approved
8. Planner agent creates M1 task cards (GitHub issues) from the specs.
9. Implementer agents start M1 (walking skeleton) in parallel, following the file-ownership rules.
