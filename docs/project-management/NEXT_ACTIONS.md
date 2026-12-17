# Next Actions

**Current state: M1 in progress; 29 of 50 cards merged** (as of 2026-12-17, `main` at `a597361`). Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md). Plan: [M1_PLAN.md](../plans/m1/M1_PLAN.md). Issues #10–#59 (CARD-M1-NN = issue #(NN+9)).

## Owner (only the owner can do or decide these)
1. Confirm the authority for merges #88–#116 (owner or coordinating session under §3.1). GitHub shows no approving review on them; see [CURRENT_STATUS.md](CURRENT_STATUS.md).
2. Confirm or change the status of [ADR-022](../change-management/adr/ADR-022-m1-settings-precedence.md). It still says Proposed, although #105 implemented it.
3. Confirm that the ADR-023 delegation applies to the session that now coordinates the work, or narrow it during the handover.
4. **Open, not decided:** Unicode NFC normalisation of passwords (PR #86). The Reviewer recommends it before the first deployment. It needs `golang.org/x/text` as a direct dependency (outside M1_PLAN §14) and a spec change; adding it after real hashes exist needs a fallback.
5. Before CARD-M1-50: decide on a public common-password corpus (option B of PR #86: source, licence, download).
6. Enable GitHub private vulnerability reporting (SPEC-004 Q11; `SECURITY.md` relies on it). The REST API reports it as disabled on 2026-12-17.
7. The repository is now public, so branch protection on `main` should be available. When enabled, require: `go-lint`, `go-test`, `go-build`, `go-integration`, `api`, `web`, `image`, `proto`, `security-policy`, `security-vuln`, `security-licenses`, `security-secrets`.
8. Dependabot major upgrades: #70 (TypeScript 7 in `tools/apigen`; its `go-lint` and `api` checks failed earlier), #95 (`@types/node` 26), #96 (Vite 8), #97 (Vitest 5). Minor: #93 (Node image), #102 (Go minor group).
9. Unanswered comment on merged PR #81: Codex (P2) asks that a G1 card have its approval before the coordinating session starts it (§3.1 item 3). Keep the rule or change it.
10. Before M1 closes: provide or name a 4 vCPU / 8 GB host for the hashing-time measurement (PR #86).
11. Before 2027-03-02: renew or remove the `faker` vulnerability exception.
12. About 55 branches belong to pull requests that are already merged. Deleting them is G2.

## In progress
| PR | Card | Gate | What it needs |
|---|---|---|---|
| #117 | CARD-M1-28 follow-up | G1 | Independent review |
| #118 | CARD-M1-14 follow-up | G1 | Out of draft, independent review |
| #119 | CARD-M1-34 auth handlers | G1 (label missing) | The vertical `apptest` tests the card requires (login → me → step-up → change password → old session rejected; CSRF on cookie writes); the `tools/modlint/rules.yaml` change moved to a Planner-owned change; `gate:G1` label; independent review. Merge #117 and #118 first. |

## Next implementation batch (proposed)
Every dependency is merged and the cards' owned paths do not overlap.

| Order | Card | Gate | Why |
|---|---|---|---|
| 1 | 15 vault, migration `0005` | G1 | critical path: unblocks 46 |
| 2 | 32 system handlers | G0 | critical path: unblocks 46 and 40 |
| 3 | 27 first-run setup service | G1 | unblocks 33 |
| 4 | 23 job queue, migration `0006` | G1 | unblocks 38 |
| 5 | 43 UI setup, login, step-up | G1 | needed by 48 |
| 6 | 44 UI empty inventory | G0 | needed by 48 |

After that: 33, 35, 36, 37, 20 (migration `0008`), 49; then 46, 38, 31; then 39, 40, 47, 48; then 50. Read the migration-order note in ADR-021 before 15, 23 and 20.

## Unassigned cards
All 21 unmerged cards are unassigned except 34 (#119): 15, 20, 23, 27, 31–33, 35–40, 43, 44, 46–50. Ready now: 15, 20, 23, 27, 32, 35, 36, 37, 43, 44, 49. Not yet ready: 31 (needs 20), 33 (27), 38 (23), 39 (33–36), 40 (28, 32–38), 46 (15, 32), 47 (46), 48 (33, 34, 43, 44, 46), 50 (all).

## Architect (spec and contract changes; not re-checked unless noted)
1. SPEC-001 §3.4: record that `change_record.site_id` has no foreign key (PR #84).
2. Record that a location rename or move advances `updated_at` of the locations below it (PR #82).
3. `api/openapi.yaml` (G1): add "locations" to the `deleteSite` description (PR #82). Still missing on 2026-12-17.
4. Say whether site and location writes record `change_record` (SPEC-001 §3.5); the Planner assigns the work if so (PR #82).
5. Password policy text (PR #86): the `password-policy` description omits the username/email overlap, invalid encoding and the white-space rule, and `errors[]` is described only for validation codes. With owner item 4, the normalisation rule.
6. `api/openapi.yaml`: an example for `tls_certificate_sha256`; Prism generates a value that violates the contract pattern (PR #83). Still missing on 2026-12-17.
7. SPEC-005: record the PR #76 behaviour approved in ADR-019, plus the `400` for invalid UTF-8 and unpaired surrogate escapes.
8. `api/openapi.yaml` (G1): add short `title` members to `x-onm-problem-types`. Still missing on 2026-12-17.
9. Client address in the access log (PR #75 finding 8).
10. HTTP server hardening (PR #75): write deadlines and a connection cap (6); a shutdown hook for event streams (7); CSP `base-uri` and `form-action` and the other items of finding 9.
11. Before M2: `Problems.Write` cannot send the `307` `device-merged` problem (PR #76 finding 6); settings need a per-key step-up attribute, and `idle <= absolute` is not enforced (PR #74).

Done since 2026-12-04: audit `seq` gaps and the anchor action name (#99), configuration versus settings precedence (ADR-022, #104, #105).

## Planner
1. Assign the redirect-port configuration key before CARD-M1-46 (PR #75, ADR-019).
2. Decide who fixes the remaining `web/scripts/check-dist.mjs` gaps (PR #73). The URL allow-list question was settled for CARD-M1-42 (#90).
3. Decide who owns `tools/modlint/rules.yaml` changes for the handler cards 32–38; #109, #113 and #119 each needed one.
4. Assign the small password follow-up (PR #86): lower the stored-hash maxima (finding 4; the Reviewer suggests about 256 MiB, t=10), refuse a password whose trimmed form is under 12 characters (8), trim in the username/email overlap check (9).
5. Assign the history-recorder fixes before any M2 caller (PR #84): top-level `[]byte` values are stored as reversible base64 and skip pattern redaction; `error` values become `{}`; a NUL in a value or field name would abort the caller's transaction. Redaction limits callers must know: name/value pairs and `admin_pwd` pass; `WithSecretFields` covers top-level fields only.
6. Assign the image follow-ups (PR #85): add `**/.npmrc` to `.dockerignore` (still missing); make `image-verify` fail, not skip, once the UI is embedded; Dependabot does not update the tool image digests in `make/image.mk`; settle `CAP_NET_RAW` for the non-root process in CARD-M1-46 and before ICMP work; add licence notices before images are distributed.
7. Assign the UI client follow-ups (PR #83): a lint rule that stops application code importing `api/mocks` (6, `eslint.config.js`; still missing); a refusal after the shared `stepUp` finished prompts again (9); rethrow an abort during a non-2xx body (12); stream abort in Node (11); the fake sends no `ETag` (7).
8. Copy into the cards before they start: CARD-M1-43 must resolve the step-up handler with `null` when the dialog closes or unmounts (PR #83 finding 10); handler cards set `errors[].pointer` (PR #86); CARD-M1-20 keeps step-up before the idempotency lookup; CARD-M1-31 calls `history.RegisterPartitions` and `EnsurePartitions` before any write (PR #84).
9. Sites and locations (PR #82): CARD-M1-38 tests location preconditions and the single-site guard and reports the right field for a too-long path after a move; refuse host-dependent time zone names such as `localtime`; M2 tables that refer to `location` need a delete hook; handler audit and the setup rename of site #1 are not atomic with the write; the M5 enrollment card considers revoking `DELETE` on `collector` and must reject a soft-deleted site.
10. Before M1 closes (CARD-M1-50): the common-password corpus decision and the reference-host hashing measurement.
11. Assign the open CARD-M1-07 findings (PR #77: N2, N4, 8–11), preferably N4 first.
12. GitHub issues of merged cards that are still open: #22 (13), #31 (22), #33 (24), #34 (25), #35 (26), #50 (41), #51 (42), #54 (45).
13. Minor: `ci-go` runs the web targets on the runner's default Node (PR #73 finding 7). Recent branches are named `codex/...` instead of `agent/<card-id>-<slug>` (AGENT_WORKFLOW §4).

Done since 2026-12-04: partition-manager fixes of PR #72 (#98, #100); concurrency cap on password verification (CARD-M1-25, #110).

## Not started
1. Redaction-gaps follow-up (G1, no card or issue yet), from the PR #63 re-review: Go URL parse errors can quote a password outside the URL; a user name with a raw `@`, space or quote disables the URL rule; a password containing a newline is not redacted in a URL; names such as `PGPASS` or `rootpass` are not keys; several SNMP community forms and SQL-style `password='a''b'` leak in free text.
