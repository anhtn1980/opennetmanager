# Agent Delivery Workflow

- **Status:** Accepted (ADR-014, owner approved 2026-12-02; G1 delegation expanded by ADR-023).
- **Applies to:** every change in this repository made by an agent or a human.

The goal is to turn work into a pipeline: **an agent proposes a detailed design → the engineer approves when the gate requires it → several agents implement in parallel → agents report back to the engineer**.

## 1. Pipeline

```
 Idea / backlog item
        │
        ▼
 [1] SPEC        Architect agent writes docs/specs/SPEC-NNN-*.md (SPEC_TEMPLATE.md)
        │        + an ADR if a material decision is involved
        ▼
 [2] GATE        Owner/engineer approves (G1/G2) ──► rejected → back to [1]
        │        (G0 work skips this gate)
        ▼
 [3] PLAN        Planner agent splits the spec into task cards (TASK_CARD_TEMPLATE.md)
        │        with file ownership, dependencies and test commands → GitHub issues
        ▼
 [4] BUILD       Implementer agents, one per card, each on its own branch/worktree
        │        (parallel only when the cards' file ownership does not overlap)
        ▼
 [5] VERIFY      CI gates + Reviewer agent (code review, security review, contract check)
        │        failure → back to [4] by the same implementer
        ▼
 [6] MERGE       Squash merge to main after green CI and review (G0), or after owner approval (G1/G2; delegation: §3.1)
        ▼
 [7] REPORT      Reporter agent: milestone/weekly report (REPORT_TEMPLATE.md) + HANDOVER update
```

## 2. Roles
| Role | Owns | Must not |
|---|---|---|
| **Owner / engineer** | Scope, approvals at G1/G2, priorities, releases | — |
| **Architect agent** | Specs, ADR drafts, contracts (OpenAPI, plugin proto, schema) | Merge its own G1 contract without approval |
| **Planner agent** | Task cards, dependency graph, issue creation, assigning cards | Change specs |
| **Implementer agent** | Code and tests for exactly one task card | Edit files outside the card's ownership list; change contracts |
| **Reviewer agent** | Code review, security review, contract-drift check, test-evidence check | Review its own code |
| **Reporter agent** | Status reports, HANDOVER, CURRENT_STATUS, CHANGELOG | Report anything without evidence |

One agent can hold several roles over time, but never Implementer and Reviewer on the same change.

## 3. Approval gates
| Gate | Who approves | Applies to |
|---|---|---|
| **G0 — automatic** | CI + Reviewer agent | Implementation inside an approved spec; tests; docs; refactors without behaviour change; bug fixes that change no contract; dev tooling |
| **G1 — engineer approval** | Owner/engineer | New or changed ADRs; OpenAPI, plugin-protocol or DB-schema changes (migrations); auth, RBAC, credential or crypto code; new dependencies with non-permissive licenses or that are large or native; anything touching collection scope or rate limits; any code path related to device writes; milestone scope changes |
| **G2 — always manual** | Owner only | Releases and tags; license changes; enabling any `*.write` capability; making the repository public; accepting external-contributor terms; deleting data or history |

When unsure, use the higher gate. An agent requests approval by opening a PR labelled `gate:G1` or `gate:G2`, with a one-paragraph summary, the decision needed, the options and a recommendation.

### 3.1 Standing delegation (ADR-023)
The owner delegates the following to the **coordinating session**, the session the owner talks to. Implementer, Reviewer, Planner and Reporter sessions receive no delegation. This section only changes who approves; the gate of a change is still decided by §3.

**May do without asking, then report:**
1. Start Reviewer sessions, send findings back to the implementer and request re-review.
2. Merge a G0 pull request.
3. Start the next task cards whose dependencies are merged and whose file ownership does not overlap, with at most 6 implementer sessions at a time.
4. Approve and merge any G1 pull request within the owner's authorized work scope, including changes covered by the previous ADR-020 exclusions. The owner can still request a direct decision on a particular PR. This delegation is an authorization to merge after independent review, not authority to submit that review on the author's behalf.

**Reserved for the owner:** all G2 actions, including permanently deleting files, branches, worktrees or data the coordinating session did not itself just create as scratch. Apply G2 when a change also falls under G2.

**Conditions for every delegated merge:**
- All CI checks succeeded on the exact head being merged (`--match-head-commit`).
- A Reviewer who did not write the change approved that exact head.
- Resolve blocking review findings before merging. Honor any explicit owner hold.

**Stop and ask when:** a pull request still fails review after 3 fix rounds; CI on `main` is red; disk space or tooling blocks the work; or a rule here does not clearly cover the case.

**Reporting:** after each batch the coordinating session tells the owner what was merged, under which item above, what remains open and which decisions are waiting. Questions that block no running work are collected into that report. A Reporter pull request records delegated merges in the status documents.

The owner can withdraw or narrow this delegation at any time.

## 4. Parallelism rules
1. **Contracts first.** Cards that implement or consume an API, plugin protocol or schema start only after that contract is merged.
2. **File ownership.** Every card lists the paths it may modify. Two cards that run at the same time must not share a path. Shared files (the generated client, migrations index, CHANGELOG) are edited only by the Planner or Reporter, or are generated.
3. **One card = one branch = one PR.** Small PRs (aim for < 400 changed lines excluding generated code).
4. **Isolated workspaces.** Each implementer works in its own git worktree or branch: `agent/<card-id>-<slug>`.
5. **No shared mutable state** between agents except through merged `main`.
6. **Blocked → stop and report.** An implementer who finds that the spec is wrong stops, records the problem on the card, and returns it to the Architect. It does not improvise a contract change.

## 5. Quality gates (CI) required for G0 merge
Format, lint, type checks; unit tests; contract tests (OpenAPI drift, plugin conformance); integration tests against PostgreSQL and the SNMP simulator; license and vulnerability scan; build of the multi-arch image. The task card's acceptance criteria must be checked off, with test output linked. **Never report a test as passing unless it ran.**

## 6. Reporting to the engineer
- **Per PR:** summary, card link, gate, test evidence, risks.
- **Per milestone and weekly (Reporter agent):** a REPORT_TEMPLATE.md report in `docs/reports/`, listing what was completed (with PR links), what is in progress, what is blocked, decisions needed (gate queue), metrics (CI pass rate, open cards, coverage) and the next plan.
- **Session end:** update `docs/handover/HANDOVER.md` (the single handover file) and `CURRENT_STATUS.md`.

## 7. Single source per kind of information
| Information | File |
|---|---|
| Current phase and state | `docs/project-management/CURRENT_STATUS.md` |
| Ordered next steps | `docs/project-management/NEXT_ACTIONS.md` |
| Resume point for the next session | `docs/handover/HANDOVER.md` |
| Decisions | `docs/change-management/DECISION_LOG.md` + `adr/` |
| Repository changes | `docs/change-management/CHANGELOG.md` |
| Work items | Task cards / GitHub issues |

`docs/handover/SESSION_SUMMARY.md` is deprecated; use HANDOVER.md.

## Templates
- [SPEC_TEMPLATE.md](SPEC_TEMPLATE.md)
- [TASK_CARD_TEMPLATE.md](TASK_CARD_TEMPLATE.md)
- [REPORT_TEMPLATE.md](REPORT_TEMPLATE.md)
- [ADR template](../change-management/ADR_TEMPLATE.md)
