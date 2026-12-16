# Project Handover

**Updated:** 2026-12-17 (status sync after the fourth and fifth M1 batches)

## Status
M1 is in progress. 29 of 50 cards are merged: 01–14, 16–19, 21, 22, 24–26, 28–30, 41, 42, 45. `main` is `a597361` and its 12 CI checks are green. New since the last handover: module lint, proto toolchain, SNMP simulator, auth tables (migration `0003`), audit log (migration `0004`), sessions and login throttling, API tokens, authentication and authorization middleware, the composition root with `onm-server serve`, and the UI shell. The server starts, but no API handler is mounted yet, so the M1 exit (`docker compose up` → login → empty inventory) is not reachable.

## Done since the last handover
- PRs #88–#116: eleven cards and their follow-ups, partition-manager fixes, the Go 1.27.5 security patch, ADR-022 (settings precedence) and ADR-023 (delegation for all G1 pull requests, superseding ADR-020). All were merged from the `anhtn1980` account with no approving review recorded on GitHub; see [CURRENT_STATUS.md](../project-management/CURRENT_STATUS.md).
- This status sync: CURRENT_STATUS, NEXT_ACTIONS, this handover, README, the changelog (14 fragments folded) and DECISION_LOG D-033 for ADR-022.

## In progress
- #117 (CARD-M1-28 follow-up) and #118 (CARD-M1-14 follow-up, draft): G1, CI green apart from cancelled runs, no review.
- #119 (CARD-M1-34 authentication handlers): builds on #117 and #118. Missing the card's vertical `apptest` tests and the `gate:G1` label; its `tools/modlint/rules.yaml` change is outside the card's owned paths.
- Six Dependabot PRs, four of them major upgrades.

## Next
Finish #117, #118 and #119 first. Then the batch in [NEXT_ACTIONS.md](../project-management/NEXT_ACTIONS.md): 15, 32, 27, 23, 43, 44.

## Awaiting owner
- Authority for merges #88–#116, and whether the ADR-023 delegation applies to the session that now coordinates.
- ADR-022 status (still Proposed).
- Unicode NFC normalisation of passwords; common-password corpus before CARD-M1-50.
- GitHub private vulnerability reporting (disabled); branch protection on `main`, now possible because the repository is public.
- Dependabot majors #70, #95, #96, #97; the unanswered Codex comment on #81; deleting about 55 branches of merged pull requests (G2).

## Notes and traps
- `main` has migrations `0001`–`0004` and `0007`; `0005`, `0006` and `0008` are still to come. A database that already has `0007` refuses lower numbers unless `ONM_ENV` is `dev` or `test`. Merged migrations cannot be edited.
- Handler cards 32–38 import across modules; #109, #113 and #119 each needed a `tools/modlint/rules.yaml` change. The Planner should own those changes (NEXT_ACTIONS Planner 3).
- Integration tests run without Docker against a local PostgreSQL 16 with `ONM_TEST_DATABASE_URL`. `initdb` and `pg_ctl` refuse to run as root.
- Go 1.27.5 and GNU make 4.4.1 on the owner's Windows machine; `make` needs a POSIX shell (Git Bash). Keep Go, lint and npm caches and temp on D:; a Go cache inside a worktree needs a folder name starting with `_` or `.`.
- Local `golangci-lint` sometimes fails inside a worktree; CI `go-lint` is authoritative.
- On a CRLF checkout, `go-tidy-check` and `security-lockfiles` report `go.sum` drift.
- Node (undici): the signal of a cloned `Request` can lose an abort after garbage collection; test aborts with forced GC.
- `.dockerignore` is an allow list: add a new top-level directory that the server needs.
- Avoid token-like literals in tests: the secret scan reads history and merge diffs. An allow entry needs G1.
- A new unrated Go advisory, even in a test-only module, turns `security-vuln` red; `image` also fails on new findings from Grype's live database.
- Read ADR-018 before writing DB cards, and the "Notes from reviews and ADRs" section of your card. Review notes not yet copied into the cards are in `NEXT_ACTIONS.md` (Planner 8).
- `redact.String` is a safety net, not a guarantee: pass secrets as keyed data or not at all.
- The plugin host is M4. No device writes before M6 (G2).
- Cite `SEC-NNN` items in PRs that touch security (SEC-088).
- Repository docs are written in English; the owner communicates in Vietnamese.

## Read first
`AGENTS.md` → `docs/development/AGENT_WORKFLOW.md` → `docs/plans/m1/M1_PLAN.md` → ADR-017, ADR-018, ADR-021, ADR-022, ADR-023 → the task card.
