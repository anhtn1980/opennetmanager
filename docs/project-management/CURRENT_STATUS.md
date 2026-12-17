# Current Status

**As of:** 2026-12-17 (`main` at `a597361`, 2026-12-16 09:44 +0700)
**Phase:** M1 in progress (29 of 50 cards merged)
**Work mode:** Parallel implementation under task cards
**Repository:** `anhtn1980/opennetmanager`

## Completed
- M1 cards merged (29): 01–14, 16–19, 21, 22, 24, 25, 26, 28, 29, 30, 41, 42, 45.
- Fourth and fifth batches (2026-12-05 to 2026-12-16): module lint (03), proto toolchain (06), SNMP simulator runtime (11), auth tables with migration `0003` (14), UI shell (42), audit log with migration `0004` (22), application wiring and `onm-server serve` (30), sessions and login throttling (25), API tokens (26), authentication middleware (29), route permissions and step-up (28).
- Follow-ups merged in the same period: partition-manager retention fixes (#98, #100), audit-chain ordering in SPEC-001 §4.3 (#99), Go 1.27.5 and `x/net` security patch (#101), settings precedence ADR-022 and its implementation (#104, #105), If-Match after the idempotency lookup (#108), composition-root import rules (#109, #113), login under a locked credential recheck (#111), generated route coverage check (#115).
- Standing delegation for all G1 pull requests: [ADR-023](../change-management/adr/ADR-023-all-g1-delegation.md), which supersedes ADR-020 (#106).
- Earlier: M1 plan (PR #9, 50 cards, 9 waves, issues #10–#59, ADR-017); M0 documentation, design review, PRD v0.1, ADR-001…021, agent workflow, roadmap v2, Apache-2.0; SPEC-001…005 approved at G1 (ADR-015, ADR-016).

## Merges since the last status update (PR #87)
All were merged from the `anhtn1980` account. The pull requests do not record whether each merge was made by the owner or by the coordinating session under AGENT_WORKFLOW §3.1, and GitHub shows no approving review on them (only automated Codex comments on some). The owner should confirm the authority for this list.

| PR | Gate label | Change |
|---|---|---|
| #88 | G0 | CARD-M1-03 module-boundary lint |
| #91 | G0 | CARD-M1-06 proto toolchain |
| #89 | G1 | CARD-M1-14 auth tables, migration `0003` |
| #90 | G1 | CARD-M1-42 UI shell |
| #92 | G1 | CARD-M1-11 SNMP simulator runtime |
| #98 | G0 | Partition retention overflow fix |
| #99 | G1 | SPEC-001 audit-chain ordering and retention anchor |
| #100 | G0 | Partition retention re-read before expiry |
| #101 | G1 | Go 1.27.5 and `x/net` v0.64.0 |
| #103 | G1 | CARD-M1-22 audit log, migration `0004` |
| #104 | G1 | ADR-022 settings precedence (status still Proposed) |
| #105 | G1 | ADR-022 fallbacks in settings |
| #106 | G1 | ADR-023 delegation for all G1 pull requests |
| #108 | G1 | CARD-M1-19 follow-up: If-Match after idempotency lookup |
| #109 | G1 | CARD-M1-03 follow-up: composition-root imports |
| #107 | G1 | CARD-M1-30 application wiring |
| #111 | G1 | CARD-M1-14 follow-up: login under a locked credential recheck |
| #110 | G1 | CARD-M1-25 sessions and login throttling |
| #112 | G1 | CARD-M1-26 API tokens |
| #113 | G1 | CARD-M1-03 follow-up: auth wiring imports |
| #114 | G1 | CARD-M1-29 authentication middleware |
| #115 | G1 | CARD-M1-30 follow-up: generated route coverage |
| #116 | G1 | CARD-M1-28 route permissions and step-up |

## Open pull requests (checked 2026-12-17)
| PR | State | Notes |
|---|---|---|
| #117 M1-28 follow-up: effective permissions for Me | open, G1 | CI: 12 checks succeeded, 2 cancelled. No review. |
| #118 M1-14 follow-up: reauthentication mutations under the account lock | draft, G1 | CI: 12 succeeded, 2 cancelled. No review. |
| #119 CARD-M1-34 authentication handlers | open, no gate label | Contains #117 and #118. CI: 12 succeeded. No review. Missing the card's vertical `apptest` tests; edits `tools/modlint/rules.yaml`, outside the card's owned paths; about 730 changed lines. |
| #70, #93, #95, #96, #97, #102 | open | Dependabot. #70 (TypeScript 7), #95 (`@types/node` 26), #96 (Vite 8) and #97 (Vitest 5) are major upgrades. |

## Verification evidence
- CI on `main` at `a597361` (checked 2026-12-17): all 12 check runs succeeded: `api`, `go-build`, `go-integration`, `go-lint`, `go-test`, `image`, `proto`, `security-licenses`, `security-policy`, `security-secrets`, `security-vuln`, `web`.
- Local run on 2026-12-16 (Linux, Go 1.27.5, Node 22.23.5, PostgreSQL 16.15 without Docker): `go build ./...` and `go vet ./...` passed; `go test ./...` 33 packages passed; `go test -tags contract ./...` 33 packages passed; `go test -count=1 -tags integration ./...` with `ONM_TEST_DATABASE_URL` 37 packages passed; `go run ./tools/modlint ./...` passed (66 packages); in `web/`, `npm ci`, `typecheck`, `lint`, `test` (302 tests in 13 files) and `build` passed.
- Not run locally: `golangci-lint`, `buf`, the `api-*` targets, the image build, the security scans, the SNMP simulator, end-to-end tests.
- This status update changes documents only.

## Known gaps in merged code
- No API handler is mounted yet: `internal/api/handlers/` does not exist on `main`. CARD-M1-34 (#119) is the first.
- The `onm-server` binary does not hold the UI yet, so `image-verify` reports the UI as `NOT CHECKED` (PR #85).
- History recorder: top-level `[]byte` and `error` values and NUL characters are mishandled (PR #84). Nothing calls the recorder yet.
- Secret scans skip the files on the gitleaks default path allowlist (PR #77, N4). `redact.String` misses the forms listed in the PR #63 re-review.
- Migrations on `main`: `0001`–`0004` and `0007`. `0005` (CARD-M1-15), `0006` (CARD-M1-23) and `0008` (CARD-M1-20) are still to come; a database that already has `0007` accepts lower numbers only with `ONM_ENV=dev` or `test`.
- The full list of open Reviewer findings is in [NEXT_ACTIONS.md](NEXT_ACTIONS.md).

## Not yet implemented
API handlers (CARD-M1-32 to 38), vault, idempotency store, job queue, first-run setup, maintenance loop, UI screens (setup, login, inventory), Compose deployment, install guide and runbook, end-to-end tests, M1 security review. The container image is built and scanned in CI and is not pushed anywhere.

## Current instruction
Continue M1: see [NEXT_ACTIONS.md](NEXT_ACTIONS.md).
