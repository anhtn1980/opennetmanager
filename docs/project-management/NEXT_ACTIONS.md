# Next Actions

**Current state: M0.5 — design hardening.** Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md).

## Owner (engineer)
1. Done 2026-12-02: ADR-007/012/013/014 accepted; `LICENSE` added. Next owner input: review the SPEC PRs below at gate G1.

## Agents (Architect role), each as a separate spec PR with `gate:G1`
2. SPEC-001 Data model v2 (`docs/specs/`), covering the entities from Design Review F4, keys, indexes, partitioning and retention.
3. SPEC-002 Identity reconciliation + golden fixtures list (ADR-013).
4. SPEC-003 Plugin protocol v0: `proto/onm/plugin/v1/*.proto` draft + manifest JSON schema (ADR-005).
5. SPEC-004 Threat model and security checklist.
6. SPEC-005 OpenAPI v0 (`api/openapi.yaml`) for M1/M2 resources (depends on 4).

Items 2, 3, 4 and 5 can run in parallel (separate files). Item 6 follows item 4.

## After the M0.5 specs are approved
7. Planner agent creates M1 task cards (GitHub issues) from the specs.
8. Implementer agents start M1 (walking skeleton) in parallel, following the file-ownership rules.
