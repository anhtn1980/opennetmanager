# ADR-021: Owner approvals for the third M1 batch, 2026-12-04

- **Status:** Accepted
- **Date:** 2026-12-04
- **Decision owner:** Project owner

## Context
PRs #82, #83, #84 and #86 touch areas that [AGENT_WORKFLOW.md](../../development/AGENT_WORKFLOW.md) §3.1 reserves for the owner: migrations and grants, session, CSRF, credential and cryptography code, and behaviour the specs do not settle. Each Reviewer listed owner decisions with a recommendation. The owner answered in chat. This ADR records those answers in the repository.

**Provenance.** The answers and the quoted Vietnamese words reached the Reporter through the coordinating session. On GitHub, only the PR #84 body records owner decisions ("relayed by the coordinating session": the revoke, the missing foreign key and the merge order). No PR body or comment read for this ADR records the approvals of #82, #83 or #86. All sessions use the same GitHub account, so the merge author does not show who decided. The owner's G1 approval of the pull request that adds this ADR confirms the record.

## Decision

### First approval, 2026-12-04 ("Duyệt cả bốn", "approve all four")
The owner approved #82, #83, #86 and #84 as the Reviewer recommended.

**PR #82: migration `0002` (sites, locations, collectors)**
1. Seed rows use fixed ids `00000000-0000-7000-8000-000000000001` (site #1) and `…000000000002` (built-in collector).
2. Site #1 is `default` / `Default site` / `UTC`; the built-in collector is `built-in` with status `offline`.
3. `collector.num` is `GENERATED ALWAYS AS IDENTITY (START WITH 2)`. Known limit: `OVERRIDING SYSTEM VALUE` bypasses it.
4. `site` and `location` have no `row_version`; the version comes from a strictly increasing `updated_at`, and a rename or move also advances the locations below. The Architect records that side effect.
5. Deleting a site with active locations is refused. A later contract change adds "locations" to the `deleteSite` description.
6. A write that would make a location path longer than 600 characters is refused. The wrongly reported field (`name` after a move) was left for CARD-M1-38.
7. The pull request size is accepted without a split.
8. `onm_app` keeps the default `DELETE` on the three tables for M1. The M5 enrollment card considers revoking `DELETE` on `collector`.
9. `change_record` entries for site and location writes are not required of this card. The Architect says whether sites and locations count; the Planner assigns the work if they do.

**PR #86: password hashing and policy (CARD-M1-21)**
- The merge, and the behaviour choices of the PR: username and email overlap rule; whole-password match against the common list, ignoring case and surrounding white space; stored hashes below m=19 MiB, t=2 or above m=1 GiB, t=16, p=16 refused; `NeedsRehash` on any parameter difference.
- Common-password list: option A (the list written in this repository) now; option B (a public corpus) is decided before CARD-M1-50.
- Review findings 8 and 9 and lower stored-hash maxima (finding 4) go into a small follow-up.
- A concurrency cap on password verification is added to CARD-M1-25 or CARD-M1-30.
- The 500 ms hashing target is accepted provisionally; it is measured on a 4 vCPU / 8 GB host before M1 closes.
- The timing difference for stored hashes with older parameters (Codex P2) is accepted for M1, on condition that it is handled before any parameter change.

**PR #83: UI API client (CARD-M1-41), session, CSRF and step-up choices**
1. With no step-up handler, or on cancel, the original `step-up-required` error is thrown.
2. A failed `stepUp` is thrown; no second prompt and no retry.
3. The client keeps no copy of the password. UI middleware must not log request bodies.
4. A call aborted while the prompt is open rejects at once; a password is sent only while a call still waits for it.
5. Parallel refusals share one prompt and one `stepUp`.
6. `same-origin` credentials and followed redirects are forced; `X-ONM-Request: 1` goes on every non-`GET` request; a caller's `Idempotency-Key` is kept.
7. The step-up retry reuses the `Idempotency-Key`. CARD-M1-20 must keep the step-up check before the idempotency lookup.
8. The client does not handle `401`. The CARD-M1-42 handler acts only on code `unauthenticated`.
9. A per-call `fetch` option is rejected.

**PR #84: migration `0007` (change history)**
- `0007` revokes `UPDATE` and `DELETE` on `change_record` from `onm_app`.
- `change_record.site_id` has no foreign key. The Architect records the exception to SPEC-001 §3.4.
- Merge after #82, once the re-review approves and CI is green.

### Second approval of #83, 2026-12-04 ("Duyệt merge #83", "approve merging #83")
After the first approval, #83 changed: in Node, after garbage collection, an aborted call could still send the password and replay the request. The fix is `eed7728`, and the Reviewer re-reviewed it with APPROVE. The owner approved the merge again.

### Merges
| PR | Merged head | Authority | Reviewer approval |
|---|---|---|---|
| #85 | `0153a16` | **Delegated:** coordinating session, §3.1 item 2 (G0); the owner was not asked | `0153a16` |
| #82 | `6bd044d` | Owner | `b6d8932`; the merged head adds only a clean merge of `main` |
| #86 | `6815449` | Owner | `d1049bc`; clean merge of `main` |
| #84 | `3ba00a0` | Owner | `c42e58a`; clean merge of `main` |
| #83 | `9e1431e` | Owner (second approval) | `eed7728`; clean merge of `main` |

For the four owner-approved heads and their reviewed parents, the Reporter checked that the merged tree equals the automatic merge. All eleven check runs succeeded on each of those four merged heads. For #85, the Reviewer reported all eleven checks passing on the merged head.

## Not decided
- **Unicode NFC normalisation of passwords.** SPEC-004 is silent. The #86 Reviewer confirmed that the same text in NFC and NFD does not verify, and recommends NFC before counting and hashing, to be decided before the first deployment. It needs `golang.org/x/text` as a direct dependency (outside the M1_PLAN §14 list) and a spec change. Adding it after real hashes exist needs a fallback. The owner has not answered.

## Consequences
- `0002` and `0007` are on `main` and cannot be edited. `0003`–`0006` have lower numbers than `0007`: a database already migrated with `0007` refuses them when `ONM_ENV` is `prod` or unset. No production database should be migrated from a build that has `0007` while a lower number is still to be merged; persistent development databases need `ONM_ENV=dev`.
- A purge of change history cannot go through `onm_app`.
- Because `change_record.site_id` has no key, adding one later needs a validating migration.
- The common-password list is not derived from leak data and will miss passwords that a ranked corpus would catch.
- Nothing bounds concurrent password verifications yet; 16 concurrent default verifications used more than 1 GB of heap in the Reviewer's measurement.

## Follow-up actions
See [NEXT_ACTIONS.md](../../project-management/NEXT_ACTIONS.md).
