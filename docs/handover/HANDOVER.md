# Project Handover

**Updated:** 2026-12-04 (Reporter session; branch `claude/m1-wave2-report`)

## Status
M1 is in progress. Thirteen of 50 cards are merged: CARD-M1-01, 02, 04, 05, 07, 08, 09, 10, 12, 16, 17, 18, 19. `main` is `de53ed7` and its five workflows are green. It has a Go module, CI with supply-chain gates, PostgreSQL migrations, OpenAPI code generation, configuration, logging/redaction, metrics, a partition manager, settings, an HTTPS server package, API HTTP helpers and a web scaffold. Nothing wires these into a running server yet.

## Done since the last handover
- PRs #72–#77 and #79 merged after Reviewer sessions; blocking findings were fixed first. The owner approved the G1 merges of #73, #75, #76 and #77.
- ADR-019 records the owner approvals. Changelog fragments folded. CARD-M1-16 and 37 wording corrected; ADR-018 and review follow-ups copied into the task cards.

## In progress
Nothing is being implemented. Dependabot PR #70 is open and unreviewed.

## Next
Merge the Reporter PR, then start the batch in `docs/project-management/NEXT_ACTIONS.md` (13, 21, 24, 41, 45; 22 after the Architect and Planner items it names).

## Awaiting owner
- GitHub private vulnerability reporting.
- Branch protection on `main`: unavailable for this private repository on its current GitHub plan (API `403`).
- PR #70.

## Notes and traps
- Go 1.27.4 and GNU make 4.4.1 are installed on the owner's Windows machine; `make` needs a POSIX shell (Git Bash). Docker and PostgreSQL are not installed: integration tests run only in CI.
- Local `golangci-lint` sometimes fails with "no go files to analyze" inside a worktree (PRs #73–#76); CI `go-lint` is authoritative. Drive D: and C: are short of space.
- On a CRLF checkout, `go-tidy-check` and `security-lockfiles` report `go.sum` drift.
- Avoid token-like literals in tests: the secret scan reads history and merge diffs, so a false positive on `main` cannot be edited away. An allow entry needs G1; a global gitleaks allowlist with `paths` and no `targetRules` blanks the whole file in `dir` mode.
- A new unrated Go advisory, even in a test-only module, turns `security-vuln` red.
- Migration `0001` is frozen. Read ADR-018 before writing DB cards, and the "Notes from reviews and ADRs" section of your card.
- `redact.String` is a safety net, not a guarantee: pass secrets as keyed data or not at all (PR #63 re-review).
- The plugin host is M4. No device writes before M6 (G2).
- Cite `SEC-NNN` items in PRs that touch security (SEC-088).
- Repository docs are written in English; the owner communicates in Vietnamese.

## Read first
`AGENTS.md` → `docs/development/AGENT_WORKFLOW.md` → `docs/plans/m1/M1_PLAN.md` → ADR-017, ADR-018, ADR-019 → the task card.
