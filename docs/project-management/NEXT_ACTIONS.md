# Next Actions

**Current state: M0.5 complete (SPEC-001…005 approved).** Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md).

## Owner
1. Turn on GitHub private vulnerability reporting for the repository (SPEC-004 Q11; a repository setting).
2. Review the M1 task-card plan when the Planner publishes it (gate G1 for the plan; the cards themselves are G0 unless they touch G1 areas).

## Agents
3. **Planner:** create the M1 task cards (GitHub issues) from SPEC-001 §9, SPEC-003 §9 (M1-relevant parts), SPEC-004 §9 and SPEC-005 §9. Use `TASK_CARD_TEMPLATE.md`. Every card lists its owned paths, and no two parallel cards share a path. Contracts come first: migrations index, `api/openapi.yaml` and `proto/` are already merged and are read-only references for implementers.
4. **Implementers:** start M1 (walking skeleton) in parallel, one card per branch. Cards that touch authentication, RBAC, sessions, vault or crypto are G1 and must cite `SEC-NNN` (SEC-088).
5. Add `buf`, OpenAPI lint (Redocly + Spectral), `govulncheck`, license and secret scans, and the multi-arch build to CI as early M1 cards.
