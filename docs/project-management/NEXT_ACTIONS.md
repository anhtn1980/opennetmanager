# Next Actions

**Current state: M1 in progress; 13 of 50 cards merged.** Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md). Plan: [M1_PLAN.md](../plans/m1/M1_PLAN.md). Issues #10–#59 (CARD-M1-NN = issue #(NN+9)).

## Owner (only the owner can do these)
1. Review and merge the Reporter pull request for [ADR-019](../change-management/adr/ADR-019-m1-wave2-approvals.md) (G1). Merging confirms the approvals recorded there.
2. Enable GitHub private vulnerability reporting (SPEC-004 Q11; `SECURITY.md` relies on it). Its state is unconfirmed: the REST query returned `404` on 2026-12-04.
3. Protect `main` with these required checks, spelled as the check runs on de53ed7: `go-lint`, `go-test`, `go-build`, `go-integration`, `api`, `web`, `security-policy`, `security-vuln`, `security-licenses`, `security-secrets`. **Blocker:** on 2026-12-04 the branch protection and ruleset APIs answered `403` "Upgrade to GitHub Pro or make this repository public to enable this feature". The repository is private; choose a plan upgrade, or wait and keep checking by hand before each merge (making the repository public is G2).
4. Decide on Dependabot PR #70 (TypeScript 5.9.3 to 7.0.2 in `tools/apigen`): unreviewed major upgrade. Its `go-lint` and `api` checks fail (cause not investigated), and its checks predate `web` and `security-*`.
5. Review G1 cards as they arrive. Migration cards 13, 23 and 24 are meant to be one batch (OQ-M1-07), but 23 waits for 14, which waits for 13; reviewing 13 and 24 together first is recommended.
6. Before 2027-03-02: renew or remove the `faker` vulnerability exception.

## Next implementation batch (proposed)
Ready now, every dependency merged: 03, 06, 11, 13, 21, 22, 24, 41, 45.

| Order | Card | Gate | Why |
|---|---|---|---|
| 1 | 13 site tables | G1 | unblocks 14, and through it the auth cards |
| 2 | 21 password hashing | G1 | needed by 25 and 27 |
| 3 | 24 change history | G1 | migration card; review with 13 (OQ-M1-07) |
| 4 | 41 UI client | G0 | starts the UI path |
| 5 | 45 container image | G0 | needed by 46 |
| 6 | 22 audit log | G1 | **critical path**; start once Architect item 1 and Planner item 1 below are answered |

03, 06 and 11 are also ready and can follow; this proposal departs from pure wave order to favour the critical path.

## Unassigned cards
All 37 unmerged cards are unassigned: 03, 06, 11, 13, 14, 15, 20–50. Not yet ready: 14 (needs 13), 15 (14, 30), 20 (30), 23 (14), 25 (14, 21), 26 (14), 27 (14, 21), 28 (14, 30), 29 (25, 26, 30), 30 (22), 31–40 and 43–44, 46–50 (see each card), 42 (41), 49 (11).

## Architect (spec and contract changes; none made yet)
1. SPEC-001 §4.3: `seq` comes from a sequence but the chain is called gap-free; a rolled-back caller transaction leaves a gap (PR #74). Decide before CARD-M1-22.
2. SPEC-001 §4.3 names the anchor action `audit.retention_anchor`; CARD-M1-22 says `audit.anchor`. Align them before CARD-M1-22 (noticed while writing this report).
3. Configuration versus settings precedence for the session timeouts and `telemetry.update_check` (PR #74). Before CARD-M1-25 and CARD-M1-30.
4. SPEC-005: record the PR #76 behaviour approved in ADR-019, plus the `400` for invalid UTF-8 and unpaired surrogate escapes.
5. `api/openapi.yaml` (G1): add short `title` members to `x-onm-problem-types`.
6. Client address in the access log (PR #75 finding 8; the Reviewer recommends the peer address, never forwarded headers).
7. HTTP server hardening (PR #75): no write deadline on non-stream responses or the redirect listener and no connection cap (6); a shutdown hook for event streams before a card adds them (7); CSP lacks `base-uri` and `form-action`, and the other items of finding 9.
8. Before M2: `Problems.Write` cannot send the `307` `device-merged` problem of SPEC-005 D20 (PR #76 finding 6); settings need a per-key step-up attribute, and `idle <= absolute` is not enforced (PR #74).

## Planner
1. Assign the partition-manager fixes of PR #72 (retention overflow; retention fixed at `Register`) before CARD-M1-22 and CARD-M1-31; recommended as a small follow-up card on `internal/platform/partman/`.
2. Assign the redirect-port configuration key before CARD-M1-46 (PR #75, ADR-019).
3. Decide who may extend the URL allow-list of `web/scripts/` (before CARD-M1-42), and who fixes the remaining `check-dist.mjs` gaps (PR #73).
4. Assign the open CARD-M1-07 findings (PR #77: N2, N4, 8–11; see the card), preferably N4 first.
5. Assign an update of `docs/development/CI.md`: it lists only the four Go checks.
6. Copy the new card notes into GitHub issues; the issues were not edited.
7. Minor: `ci-go` runs the web targets on the runner's default Node (PR #73 finding 7); `README.md` "Current phase" is out of date.

## Not started
1. Redaction follow-up (G1, no card or issue yet), from the PR #63 re-review: Go URL parse errors can quote a password outside the URL; a user name with a raw `@`, space or quote disables the URL rule; a password containing a newline is not redacted in a URL; names such as `PGPASS` or `rootpass` are not keys; several SNMP community forms and SQL-style `password='a''b'` leak in free text.
