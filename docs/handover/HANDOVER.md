# Project Handover

**Updated:** 2026-12-04 (Reporter session, third M1 batch)

## Status
M1 is in progress. Eighteen of 50 cards are merged: CARD-M1-01, 02, 04, 05, 07, 08, 09, 10, 12, 13, 16, 17, 18, 19, 21, 24, 41, 45. `main` is `b3d47ac` and its six workflows are green. New since the last handover: site, location and collector tables and services (migration `0002`), password hashing and policy, change history (migration `0007`), the UI API client with mocks, and the `onm-server` container image. Nothing wires the packages into a running server yet.

## Done since the last handover
- #81 added the standing delegation (ADR-020, AGENT_WORKFLOW §3.1).
- #85 merged under that delegation (G0). #82, #86, #84 and #83 merged with owner approval after Reviewer sessions.
- ADR-021 records those approvals and merges; ADR-020 status corrected to Accepted. Changelog fragments folded.

## In progress
Nothing is being implemented. Dependabot PR #70 is open and unreviewed.

## Next
Merge the Reporter PR, then start CARD-M1-14, 42, 03, 06 and 11 (`docs/project-management/NEXT_ACTIONS.md`). Settle the URL allow-list question before 42. CARD-M1-22, which blocks CARD-M1-30, waits for two Architect answers and the partition-manager fix.

## Awaiting owner
- Unicode NFC normalisation of passwords (open).
- Common-password corpus, before CARD-M1-50.
- GitHub private vulnerability reporting.
- PR #70; the unanswered Codex comment on #81.
- Branch protection on `main`: unavailable for this private repository on its current GitHub plan.

## Notes and traps
- `main` has migrations `0001`, `0002` and `0007`; `0003`–`0006` are still to come. A database that already has `0007` refuses them unless `ONM_ENV` is `dev` or `test`. Merged migrations cannot be edited.
- Go 1.27.4 and GNU make 4.4.1 are installed on the owner's Windows machine; `make` needs a POSIX shell (Git Bash). Docker and PostgreSQL are not installed: integration tests run only in CI.
- Drive C: fell below 1 GB free during this batch. Keep Go, lint and npm caches and temp on D:; a Go cache inside a worktree needs a folder name starting with `_` or `.`.
- Local `golangci-lint` sometimes fails with "no go files to analyze" or cannot load packages inside a worktree; CI `go-lint` is authoritative.
- On a CRLF checkout, `go-tidy-check` and `security-lockfiles` report `go.sum` drift.
- Node (undici): the signal of a cloned `Request` can lose an abort after garbage collection; test aborts with forced GC (`web/src/api/client/client.test.ts`).
- `.dockerignore` is an allow list: add a new top-level directory that the server needs.
- Avoid token-like literals in tests: the secret scan reads history and merge diffs. An allow entry needs G1.
- A new unrated Go advisory, even in a test-only module, turns `security-vuln` red; `image` also fails on new findings from Grype's live database.
- Read ADR-018 before writing DB cards, and the "Notes from reviews and ADRs" section of your card. Third-batch notes are in `NEXT_ACTIONS.md`, not yet in the cards.
- `redact.String` is a safety net, not a guarantee: pass secrets as keyed data or not at all.
- The plugin host is M4. No device writes before M6 (G2).
- Cite `SEC-NNN` items in PRs that touch security (SEC-088).
- Repository docs are written in English; the owner communicates in Vietnamese.

## Read first
`AGENTS.md` → `docs/development/AGENT_WORKFLOW.md` → `docs/plans/m1/M1_PLAN.md` → ADR-017, ADR-018, ADR-020, ADR-021 → the task card.
