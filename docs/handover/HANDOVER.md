# Project Handover

**Updated:** 2026-12-02 (coordinator session; branch `claude/m0.5-decisions`)

## Status
M0.5 Design hardening is complete: SPEC-001…005 are approved and merged (PRs #2–#5, #7). The repository still contains documentation and contracts only (proto and JSON schemas), with no application code.

## Done in this session
- Design review, PRD, ADR-001…014, agent workflow and license (PR #1).
- SPEC-001…004 were written by 4 parallel agent sessions, cross-reviewed by the coordinator (alignment rules C1–C16), revised, approved by the owner and merged (PRs #2–#5).
- SPEC-005 (OpenAPI v0) was written by a fifth session and approved. ADR-016 records its decisions, and SPEC-001 revision 3 added the columns the API needs.
- ADR-015 records the owner decisions A–F. ADR-004/005/008/009 are amended. PRD §4 retention is updated. The specs index is at `docs/specs/README.md`. `DATABASE_SCHEMA.md` is marked superseded.

## In progress
Nothing.

## Next
Create the M1 task cards (Planner role), then start M1 implementation (see `docs/project-management/NEXT_ACTIONS.md`).

## Awaiting owner
- Turn on GitHub private vulnerability reporting (SPEC-004 Q11).
- Review of the M1 task-card plan.

## Notes and traps
- The plugin host is **M4**, not M2. M2 uses the built-in SNMP collector, which must emit the SPEC-003 `Identifier`/observation shapes.
- No device writes before M6 (G2). No `*.write` capability exists anywhere.
- Cite `SEC-NNN` items in PRs that touch security (SEC-088).
- `buf` has not been run on the protos yet; add it to CI in M1.
- Repository docs are written in English; the owner communicates in Vietnamese.

## Read first
`AGENTS.md` → `docs/development/AGENT_WORKFLOW.md` → `docs/specs/README.md` → ADR-015 → the relevant SPEC.
