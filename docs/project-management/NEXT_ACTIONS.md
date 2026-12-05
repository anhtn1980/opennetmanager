# Next Actions

**Current state: M1 in progress; 18 of 50 cards merged.** Process: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md). Plan: [M1_PLAN.md](../plans/m1/M1_PLAN.md). Issues #10–#59 (CARD-M1-NN = issue #(NN+9)).

## Owner (only the owner can do or decide these)
1. Review and merge the Reporter pull request for [ADR-021](../change-management/adr/ADR-021-m1-batch3-approvals.md) (G1). Merging confirms the approvals recorded there.
2. **Open, not decided:** Unicode NFC normalisation of passwords (PR #86). The Reviewer recommends it, before the first deployment. It needs `golang.org/x/text` as a direct dependency (outside M1_PLAN §14) and a spec change; adding it after real hashes exist needs a fallback.
3. Before CARD-M1-50: decide on a public common-password corpus (option B of PR #86: source, licence, download).
4. Enable GitHub private vulnerability reporting (SPEC-004 Q11; `SECURITY.md` relies on it). Its state is unconfirmed: the REST query returned `404` on 2026-12-04.
5. Branch protection on `main` is unavailable for this private repository on its plan (API `403`, 2026-12-04). When it is available, require: `go-lint`, `go-test`, `go-build`, `go-integration`, `api`, `web`, `image`, `security-policy`, `security-vuln`, `security-licenses`, `security-secrets`.
6. Dependabot PR #70 (TypeScript 5.9.3 to 7.0.2 in `tools/apigen`): unreviewed major upgrade. Its `go-lint` and `api` checks fail (cause not investigated), and its checks predate `web`, `image` and `security-*`.
7. Unanswered comment on merged PR #81: Codex (P2) asks that a G1 card have its approval before the coordinating session starts it (§3.1 item 3). Keep the rule or change it.
8. Before M1 closes: provide or name a 4 vCPU / 8 GB host for the hashing-time measurement (PR #86).
9. Before 2027-03-02: renew or remove the `faker` vulnerability exception.

## Next implementation batch (proposed)
Every dependency is merged and the cards' owned paths do not overlap: 03, 06, 11, 14, 42. CARD-M1-22 also has its dependencies merged but is held (below).

| Order | Card | Gate | Why / condition |
|---|---|---|---|
| 1 | 14 auth tables, migration `0003` | G1 | unblocks 23, 25, 26 and 27; read the ADR-018 notes on the card and the migration-order note in ADR-021 |
| 2 | 42 UI shell | G0 | starts the UI screens; settle Planner item 3 first; the `401` handler acts only on code `unauthenticated` |
| 3 | 03 module lint | G0 | ready |
| 4 | 06 proto toolchain | G0 | ready |
| 5 | 11 device simulator | G0 | ready; unblocks 49 |
| held | 22 audit log | G1 | **critical path** (30 waits for it). Needs Architect items 1 and 2 and Planner item 1 |

## Unassigned cards
All 32 unmerged cards are unassigned: 03, 06, 11, 14, 15, 20, 22, 23, 25–40, 42–44, 46–50. Not yet ready: 15 (needs 14, 30), 20 (30), 23 (14), 25–27 (14), 28 (14, 30), 29 (25, 26, 30), 30 (22), 31–40 (see each card), 43 and 44 (42), 46 (15, 32), 47 and 48 (46 and others), 49 (11), 50 (all).

## Architect (spec and contract changes; none made yet)
Before CARD-M1-22, 25 and 30:
1. SPEC-001 §4.3: `seq` comes from a sequence but the chain is called gap-free; a rolled-back caller transaction leaves a gap (PR #74). Before CARD-M1-22.
2. SPEC-001 §4.3 names the anchor action `audit.retention_anchor`; CARD-M1-22 says `audit.anchor`. Align them before CARD-M1-22.
3. Configuration versus settings precedence for the session timeouts and `telemetry.update_check` (PR #74). Before CARD-M1-25 and 30.

From the third batch:

4. SPEC-001 §3.4: record that `change_record.site_id` has no foreign key (PR #84).
5. Record that a location rename or move advances `updated_at` of the locations below it (PR #82).
6. `api/openapi.yaml` (G1): add "locations" to the `deleteSite` description (PR #82).
7. Say whether site and location writes record `change_record` (SPEC-001 §3.5); the Planner assigns the work if so (PR #82).
8. Password policy text (PR #86): the `password-policy` description omits the username/email overlap, invalid encoding and the white-space rule, and `errors[]` is described only for validation codes. With owner item 2, the normalisation rule.
9. `api/openapi.yaml`: an example for `tls_certificate_sha256`; Prism generates a value that violates the contract pattern (PR #83).

Earlier:

10. SPEC-005: record the PR #76 behaviour approved in ADR-019, plus the `400` for invalid UTF-8 and unpaired surrogate escapes.
11. `api/openapi.yaml` (G1): add short `title` members to `x-onm-problem-types`.
12. Client address in the access log (PR #75 finding 8).
13. HTTP server hardening (PR #75): write deadlines and a connection cap (6); a shutdown hook for event streams (7); CSP `base-uri` and `form-action` and the other items of finding 9.
14. Before M2: `Problems.Write` cannot send the `307` `device-merged` problem (PR #76 finding 6); settings need a per-key step-up attribute, and `idle <= absolute` is not enforced (PR #74).

## Planner
1. Assign the partition-manager fixes of PR #72 (retention overflow; retention fixed at `Register`) before CARD-M1-22 and 31; recommended as a small card on `internal/platform/partman/`.
2. Assign the redirect-port configuration key before CARD-M1-46 (PR #75, ADR-019).
3. Decide who may extend the URL allow-list of `web/scripts/` (before CARD-M1-42), and who fixes the remaining `check-dist.mjs` gaps (PR #73).
4. Add a concurrency cap on password verification to the acceptance criteria of CARD-M1-25 or 30 (PR #86; approved, ADR-021). Do this before either starts.
5. Assign the small password follow-up (PR #86): lower the stored-hash maxima (finding 4; the Reviewer suggests about 256 MiB, t=10), refuse a password whose trimmed form is under 12 characters (8), trim in the username/email overlap check (9).
6. Assign the history-recorder fixes before any M2 caller (PR #84): top-level `[]byte` values are stored as reversible base64 and skip pattern redaction; `error` values become `{}`; a NUL in a value or field name would abort the caller's transaction (database side not run). Redaction limits callers must know: name/value pairs and `admin_pwd` pass; `WithSecretFields` covers top-level fields only.
7. Assign the image follow-ups (PR #85): add `**/.npmrc` to `.dockerignore`; make `image-verify` fail, not skip, once CARD-M1-30 embeds the UI; add `image` to `docs/development/CI.md`; Dependabot does not update the tool image digests in `make/image.mk`; settle `CAP_NET_RAW` for the non-root process in CARD-M1-46 and before ICMP work; add licence notices before images are distributed.
8. Assign the UI client follow-ups (PR #83): a lint rule that stops application code importing `api/mocks` (6, `eslint.config.js`); a refusal after the shared `stepUp` finished prompts again (9); rethrow an abort during a non-2xx body (12); stream abort in Node (11); the fake sends no `ETag` (7).
9. Copy into the cards: CARD-M1-43 must resolve the step-up handler with `null` when the dialog closes or unmounts (PR #83 finding 10); CARD-M1-42 `401` handling only on `unauthenticated`; CARD-M1-20 keeps step-up before the idempotency lookup; CARD-M1-25 answers a damaged hash like a wrong password and handles the older-parameter timing difference before any parameter change; handler cards set `errors[].pointer` (PR #86); CARD-M1-30 and 31 call `history.RegisterPartitions` and `EnsurePartitions` before any write (PR #84).
10. Sites and locations (PR #82): CARD-M1-38 tests location preconditions and the single-site guard and reports the right field for a too-long path after a move; refuse host-dependent time zone names such as `localtime`; M2 tables that refer to `location` need a delete hook; handler audit and the setup rename of site #1 are not atomic with the write; the M5 enrollment card considers revoking `DELETE` on `collector` and must reject a soft-deleted site.
11. Before M1 closes (CARD-M1-50): the common-password corpus decision and the reference-host hashing measurement.
12. Assign the open CARD-M1-07 findings (PR #77: N2, N4, 8–11), preferably N4 first.
13. GitHub issues: those of merged CARD-M1-13, 24, 41 and 45 (#22, #33, #50, #54) are still open; card notes were not copied into issues.
14. Minor: `docs/development/CI.md` lists only the Go checks; `ci-go` runs the web targets on the runner's default Node (PR #73 finding 7); `README.md` "Current phase" is out of date.

## Not started
1. Redaction-gaps follow-up (G1, no card or issue yet), from the PR #63 re-review: Go URL parse errors can quote a password outside the URL; a user name with a raw `@`, space or quote disables the URL rule; a password containing a newline is not redacted in a URL; names such as `PGPASS` or `rootpass` are not keys; several SNMP community forms and SQL-style `password='a''b'` leak in free text.
