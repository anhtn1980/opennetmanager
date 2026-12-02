# Project Handover

**Updated:** 2026-12-02 (coordinator session; branch `claude/m1-plan-close`)

## Status
M0.5 is complete and the M1 plan is approved and merged (PR #9): 50 task cards in 9 waves, GitHub issues #10–#59, ADR-017. The repository still contains documentation and contracts only, with no application code.

## Done in this session
- Design review, PRD, ADR-001…014, agent workflow and license (PR #1).
- SPEC-001…004 were written by 4 parallel agent sessions, cross-reviewed by the coordinator (alignment rules C1–C16), revised, approved by the owner and merged (PRs #2–#5).
- SPEC-005 (OpenAPI v0) was written by a fifth session and approved. ADR-016 records its decisions, and SPEC-001 revision 3 added the columns the API needs.
- ADR-015 records the owner decisions A–F. ADR-004/005/008/009 are amended. PRD §4 retention is updated. The specs index is at `docs/specs/README.md`. `DATABASE_SCHEMA.md` is marked superseded.

## In progress
Nothing.

## Next
Start M1 wave 0: CARD-M1-01 (issue #10), then wave 1 (see `docs/project-management/NEXT_ACTIONS.md`).

## Awaiting owner
- Turn on GitHub private vulnerability reporting (SPEC-004 Q11).
- Branch protection on `main` once CARD-M1-02 merges; review of G1 cards as they arrive.

## Notes and traps
- The plugin host is **M4**, not M2. M2 uses the built-in SNMP collector, which must emit the SPEC-003 `Identifier`/observation shapes.
- No device writes before M6 (G2). No `*.write` capability exists anywhere.
- Cite `SEC-NNN` items in PRs that touch security (SEC-088).
- `buf` has not been run on the protos yet; add it to CI in M1.
- Repository docs are written in English; the owner communicates in Vietnamese.

## Read first
`AGENTS.md` → `docs/development/AGENT_WORKFLOW.md` → `docs/specs/README.md` → ADR-015 → the relevant SPEC.
