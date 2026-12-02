# CARD-M1-21: Password hashing and policy (Argon2id)

- **Spec:** SPEC-004 §9 SEC-C1 (password part)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-21-auth-password`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 1
- **Labels:** `gate:G1` `milestone:M1` `wave:1` `area:auth` `size:S`

## Goal
Argon2id hashing with per-hash parameters, a password policy and an offline common-password check.

## Owned paths (may modify only these)
- `internal/auth/password/`
- `docs/change-management/unreleased/CARD-M1-21.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 SEC-002, §6 (login <= 500 ms)
- SPEC-005 `password-policy` problem code

## Acceptance criteria
- [ ] Argon2id PHC strings with default m=64 MiB, t=3, p=1; never below m=19 MiB, t=2 (constructor rejects weaker settings); parameters read from the stored hash; `NeedsRehash()` reports outdated parameters (SEC-002).
- [ ] Policy: length >= 12 (counted in runes), rejected if in the bundled offline common-password list (embedded file, source and license documented), username/email substrings rejected; errors map to the `password-policy` problem with machine-readable reasons.
- [ ] Constant-time compare; a dummy hash verification for unknown users so timing does not enumerate accounts (consumed by CARD-M1-25).
- [ ] Benchmark on the reference host (4 vCPU) shows a login hash verification <= 500 ms (recorded in the PR) (SPEC-004 §6).
- [ ] Tests: PHC round trip, parameter floor, rehash detection, policy table, no password in `%v`/log output (canary). `go test ./internal/auth/password/...`. PR cites SEC-002; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-21.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-002

## Out of scope
- Sessions, throttling, tokens, setup (CARD-M1-25…27).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
