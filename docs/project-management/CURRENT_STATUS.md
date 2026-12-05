# Current Status

**As of:** 2026-12-04
**Phase:** M1 in progress (18 of 50 cards merged)
**Work mode:** Parallel implementation under task cards
**Repository:** `anhtn1980/opennetmanager`

## Completed
- M1 cards merged (18): 01, 02, 04, 05, 07, 08, 09, 10, 12, 13, 16, 17, 18, 19, 21, 24, 41, 45.
- Third batch (2026-12-04): 45 container image (#85), 13 sites, locations and collectors with migration `0002` (#82), 21 password hashing and policy (#86), 24 change history with migration `0007` (#84), 41 UI API client (#83).
- Standing delegation to the coordinating session: [ADR-020](../change-management/adr/ADR-020-delegated-approval.md), AGENT_WORKFLOW §3.1 (#81).
- Owner approvals: [ADR-019](../change-management/adr/ADR-019-m1-wave2-approvals.md) (second batch) and [ADR-021](../change-management/adr/ADR-021-m1-batch3-approvals.md) (third batch).
- Dependencies with known advisories upgraded (PR #79).
- M1 plan merged (PR #9): 50 cards, 9 waves; GitHub issues #10–#59; ADR-017 accepted.
- M0 documentation foundation; design review 2026-12, PRD v0.1, ADR-001…015, agent workflow, roadmap v2, Apache-2.0 `LICENSE`/`NOTICE`.
- Specs approved at G1 (2026-12-02): [SPEC-001](../specs/SPEC-001-data-model-v2.md), [SPEC-002](../specs/SPEC-002-identity-reconciliation.md), [SPEC-003](../specs/SPEC-003-plugin-protocol-v0.md), [SPEC-004](../specs/SPEC-004-threat-model.md), [SPEC-005](../specs/SPEC-005-openapi-v0.md) (ADR-015, ADR-016).

## Merges since the last status update (PR #80)
| PR | Gate | Authority |
|---|---|---|
| #81 ADR-020 | G1 | Owner |
| #85 CARD-M1-45 | G0 | **Delegated**: coordinating session, §3.1 item 2 |
| #82 CARD-M1-13 | G1 | Owner |
| #86 CARD-M1-21 | G1 | Owner |
| #84 CARD-M1-24 | G1 | Owner |
| #83 CARD-M1-41 | G1 | Owner (approved again after the abort fix) |

## Verification evidence
- CI on `main` at b3d47ac (checked 2026-12-04): the workflows `ci-go`, `ci-integration`, `ci-api`, `ci-web`, `ci-security` and `ci-image` succeeded. Check runs, all successful: `api`, `go-build`, `go-integration`, `go-lint`, `go-test`, `image`, `security-licenses`, `security-policy`, `security-secrets`, `security-vuln`, `web`.
- `image` job on #85 (Reviewer report): linux/amd64 13,973,939 bytes and linux/arm64 13,269,081 bytes; amd64 smoke test ran, arm64 was inspected but not executed.
- Not run yet: `buf` on the protos (CARD-M1-06); the pre-commit secret-scan hook; password hashing time on the reference host (4 vCPU / 8 GB); the UI client in a real browser.
- This status update changes documents only; no code test was run for it locally.

## Known gaps in merged code
- Nothing bounds concurrent password verifications (64 MiB each; PR #86).
- History recorder: top-level `[]byte` and `error` values and NUL characters are mishandled (PR #84). Nothing calls the recorder yet.
- The `onm-server` binary does not hold the UI yet, so `image-verify` reports the UI as `NOT CHECKED` (PR #85, until CARD-M1-30).
- Very large partition retention values can expire the current partition (PR #72; nothing calls the drop yet).
- Secret scans skip the files on the gitleaks default path allowlist (PR #77, N4). `redact.String` misses the forms listed in the PR #63 re-review.
- The full list of open Reviewer findings is in [NEXT_ACTIONS.md](NEXT_ACTIONS.md).

## Not yet implemented
Login, sessions, tokens and authorization; vault; audit log; application wiring (no `serve` command); API handlers; UI screens; collector runtime; Compose deployment. The HTTP server, API helpers, settings, partition manager, password, history, inventory and collector packages exist but the application does not wire them. The UI API client has no screens that use it. The container image is built and scanned in CI and is not pushed anywhere.

## Current instruction
Continue M1: see [NEXT_ACTIONS.md](NEXT_ACTIONS.md).
