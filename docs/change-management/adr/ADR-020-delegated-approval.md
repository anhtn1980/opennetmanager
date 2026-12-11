# ADR-020: Delegated approval for M1 delivery (autonomy level B)

- **Status:** Superseded by [ADR-023](ADR-023-all-g1-delegation.md) (originally accepted in PR #81 on 2026-12-04)
- **Date:** 2026-12-04
- **Decision owner:** Project owner

## Context
During the second M1 batch the owner was asked to approve almost every step: starting reviewers, sending findings back, each merge, starting the next cards. The owner asked for more autonomy and fewer approvals. The coordinating session proposed two levels; the owner chose level B in chat on 2026-12-04.

## Decision
The coordinating session receives the standing delegation written in [AGENT_WORKFLOW.md](../../development/AGENT_WORKFLOW.md) §3.1. In short, it may run reviews and fix rounds, merge G0 pull requests, start the next cards, and merge a limited set of G1 pull requests, then report afterwards. Gate definitions in §3 do not change. G2, permanent deletion and the G1 areas listed in §3.1 stay with the owner.

The level-B proposal gave PRs #75 and #76 as examples of delegable G1 work. Under the rules as written here they are **not** delegable, because #75 contains TLS certificate code and #76 contains CSRF and cursor-signing code. The written rules take precedence over the examples.

## Options considered
| Option | Result |
|---|---|
| Keep asking at every step | Rejected: the owner is the bottleneck |
| Level A: automate reviews, fix rounds and G0 merges only | Not chosen |
| **Level B: level A, plus starting the next cards and a limited set of G1 merges** | **Chosen** |

## Consequences
- Some G1 pull requests merge before the owner has seen them. The batch report lists each one so that it can be reverted.
- GitHub branch protection is unavailable for this private repository (PR #80), so no server-side rule enforces the checks. The conditions in §3.1 rest on process discipline.
- Running several batches without stops uses more of the usage allowance.
- The owner can withdraw or narrow the delegation at any time, in chat or by editing §3.1.

## Follow-up actions
- The first batch report after acceptance states, for every merge, the authority used. The owner reviews whether the limits are right.
