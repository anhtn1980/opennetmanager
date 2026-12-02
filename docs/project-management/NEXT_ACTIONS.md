# Next Actions

**Current state: M0.5 — 4 of 5 specs approved.** Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md).

## Owner
1. Turn on GitHub private vulnerability reporting for the repository (SPEC-004 Q11; it is a repository setting).

## Agents
2. **SPEC-005 OpenAPI v0** (`api/openapi.yaml` + `docs/specs/SPEC-005-openapi-v0.md`, gate G1). It must cover the M1/M2 resources from SPEC-001, the identity review endpoints from SPEC-002 §4.2, the permissions and `export` from ADR-008/ADR-015, the SSE events, problem+json errors, cursor pagination, and the per-operation permission declaration required by SEC-010.
3. After SPEC-005 is approved, the Planner agent creates the M1 task cards (GitHub issues) from the card lists in SPEC-001 §9, SPEC-003 §9 (M1-relevant parts), SPEC-004 §9 and SPEC-005. Ownership must not overlap.
4. Implementer agents then start M1 (walking skeleton) in parallel.
