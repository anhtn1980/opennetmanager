# Project Handover

**Updated:** 2026-12-02 — design review session (branch `claude/opennetmanager-design-review-a7f262`)

## Status
M0 complete; **M0.5 Design hardening** in progress. Documentation only, no code yet. The owner accepted scope and stack on 2026-12-02 and delegated the license and config-backup decisions to the agent.

## Done this session
- Deep design review → `docs/architecture/DESIGN_REVIEW_2026-12.md` (14 findings).
- PRD v0.1 → `docs/product/PRODUCT_REQUIREMENTS.md` (personas, scale tiers, NFRs).
- ADR-001…014 → `docs/change-management/adr/`.
- Agent workflow + templates → `docs/development/AGENT_WORKFLOW.md`, `SPEC_TEMPLATE.md`, `TASK_CARD_TEMPLATE.md`, `REPORT_TEMPLATE.md`.
- Roadmap v2, Backlog, Decision Log, Current Status and Next Actions rewritten.

## In progress
None. The session ended on clean document state.

## Next
See `docs/project-management/NEXT_ACTIONS.md`: owner confirms ADR-007/012/013/014, then the SPEC-001…005 spec PRs.

## Awaiting owner decision
- ADR-007, ADR-012, ADR-013 and ADR-014 (status Proposed).
- Adding the official Apache-2.0 `LICENSE` file (G2).

## Notes and traps
- No device-write code until M6 (G2). Plugins with `*.write` capabilities must be rejected.
- Do not start M1 coding before the M0.5 specs pass G1.
- `SESSION_SUMMARY.md` is deprecated; this file is the single handover.
- Repository docs are in English; owner communication is in Vietnamese.

## Read first
`AGENTS.md` → `docs/development/AGENT_WORKFLOW.md` → `docs/architecture/DESIGN_REVIEW_2026-12.md` → `docs/product/PRODUCT_REQUIREMENTS.md` → `docs/change-management/DECISION_LOG.md` → `docs/project-management/ROADMAP.md`.
