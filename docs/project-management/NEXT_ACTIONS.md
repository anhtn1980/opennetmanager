# Next Actions

**Current state: M1 in progress; 7 of 50 cards merged.** Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md). Plan: [M1_PLAN.md](../plans/m1/M1_PLAN.md). Issues #10–#59 (CARD-M1-NN = issue #(NN+9)).

## Owner
1. Enable GitHub private vulnerability reporting (SPEC-004 Q11).
2. Set branch protection on `main` with the required checks in `docs/development/CI.md` (`go-lint`, `go-test`, `go-build`, `go-integration`) plus `api`.
3. Review G1 cards as they arrive; migration cards 13, 23 and 24 as one batch (OQ-M1-07).

## Agents
4. Rest of wave 1: CARD-M1-03, 06, 07, 08, 11.
5. Now unblocked from wave 2: CARD-M1-12 (critical path), 13 (G1), 16, 18 (G1), 19 (G1).
6. Redaction follow-up: close the gaps listed in the PR #63 re-review (gate G1).
7. **Planner:** copy the follow-up notes of ADR-018 into the affected cards and issues.
8. Open Dependabot PR #70 (TypeScript 5.9 to 7.0 in `tools/apigen`): major upgrade, review before merging.
