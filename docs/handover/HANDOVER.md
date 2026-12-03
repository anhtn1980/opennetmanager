# Project Handover

**Updated:** 2026-12-03 (coordinator session; branch `claude/m1-wave1-report`)

## Status
M1 is in progress. Seven of 50 cards are merged: CARD-M1-01, 02, 04, 05, 09, 10, 17. `main` has a Go module, CI, PostgreSQL migrations, OpenAPI code generation, configuration, logging/redaction and metrics.

## Done in this session
- M1 plan approved (ADR-017) and issues #10–#59 created.
- Implementer and Reviewer sessions per card; review findings were fixed before merge. Owner approved G1 PRs #63, #64 and #67.
- ADR-018 records the partition-management decision. Changelog fragments folded.

## In progress
Nothing is being implemented. Dependabot PR #70 is open.

## Next
See `docs/project-management/NEXT_ACTIONS.md`.

## Awaiting owner
- GitHub private vulnerability reporting and branch protection on `main`.

## Notes and traps
- Go 1.27.4 and GNU make 4.4.1 are installed on the owner's Windows machine; `make` needs a POSIX shell (Git Bash). Docker and PostgreSQL are not installed: integration tests run only in CI.
- Migration `0001` is frozen. Read ADR-018 before writing DB cards.
- `redact.String` is a safety net, not a guarantee: pass secrets as keyed data or not at all (PR #63 re-review).
- The plugin host is M4. No device writes before M6 (G2).
- Cite `SEC-NNN` items in PRs that touch security (SEC-088).
- Repository docs are written in English; the owner communicates in Vietnamese.

## Read first
`AGENTS.md` → `docs/development/AGENT_WORKFLOW.md` → `docs/plans/m1/M1_PLAN.md` → ADR-017, ADR-018 → the task card.
