# CARD-M1-50: M1 security evidence and threat-model review

- **Spec:** SPEC-004 SEC-089, §7 acceptance; ADR-014 reporting
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-50-sec-review`
- **Depends on:** every other M1 card (all merged)
- **Estimate:** M (≤ 2 days)
- **Wave:** 8 · **on the critical path**
- **Labels:** `gate:G1` `milestone:M1` `wave:8` `area:docs` `size:M` `critical-path`

## Goal
Close M1: check every M1-tagged SEC item against evidence, review the threat model for new flows and record gaps. Reviewer role, not the implementer of any other card.

## Owned paths (may modify only these)
- `docs/security/M1_SEC_EVIDENCE.md`
- `docs/change-management/unreleased/CARD-M1-50.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 §5 (all M1 items), §5.14, §7, SEC-089
- M1_PLAN SEC mapping table
- CI logs and the PRs of every M1 card

## Acceptance criteria
- [ ] `M1_SEC_EVIDENCE.md` lists each M1-tagged SEC item with the card, the PR, the test or review that proves it, and its status (met / partially met / not met); "met" requires a linked test run or review comment, never an assumption.
- [ ] Section "New flows since SPEC-004": management listener for `/metrics`, setup token on console, TLS bootstrap, idempotency storage; each with a threat note and an owner decision where needed.
- [ ] Gaps found become issues or open questions with a recommendation; the Architect, not this card, edits SPEC-004.
- [ ] Residual risks RR-01…RR-09 re-read for M1 impact. Owner sign-off requested (G1) as the M1 security gate.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-50.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-089

## Out of scope
- Editing SPEC-004 (Architect).
- Penetration test (M5, SEC-090).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
