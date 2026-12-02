# Next Actions

**Current state: M1 plan approved (ADR-017); implementation not started.** Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md). Plan: [M1_PLAN.md](../plans/m1/M1_PLAN.md). Issues #10–#59 (CARD-M1-NN = issue #(NN+9)).

## Owner
1. Enable GitHub private vulnerability reporting (SPEC-004 Q11; a repository setting).
2. After CARD-M1-02 merges, set branch protection on `main` with the required checks from `docs/development/CI.md`.
3. Review G1 cards as they arrive; migration cards 13, 23 and 24 are reviewed as one batch (OQ-M1-07).

## Agents
4. **Implementer:** CARD-M1-01 (repository skeleton, issue #10), the only wave-0 card and the start of the critical path.
5. **Implementers, wave 1 (4–6 at a time):** CARD-M1-04 (critical path), 02, 05, 06, 07, 08, 09, 10, 11, 17, then 03.
6. Every G1 card cites `SEC-NNN` (SEC-088). Cards write changelog fragments in `docs/change-management/unreleased/`; no card edits shared files outside its ownership list.
7. **Reporter:** fold fragments into CHANGELOG, CURRENT_STATUS and HANDOVER after each wave.
