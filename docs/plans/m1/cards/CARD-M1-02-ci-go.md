# CARD-M1-02: CI: Go format, lint, unit and integration workflows; PR template

- **Spec:** AGENT_WORKFLOW §5; SPEC-004 SEC-082, SEC-088
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-02-ci-go`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:ci` `size:S`

## Goal
Add the Go quality gates as GitHub Actions workflows (one workflow per concern) and the pull-request template that forces gate and SEC citations.

## Owned paths (may modify only these)
- `.github/workflows/ci-go.yml`
- `.github/workflows/ci-integration.yml`
- `.github/pull_request_template.md`
- `.golangci.yml`
- `make/go.mk`
- `docs/development/CI.md`
- `docs/change-management/unreleased/CARD-M1-02.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- docs/development/AGENT_WORKFLOW.md §3 and §5
- SPEC-004 §5.13 (SEC-080…083), SEC-088
- docs/development/TEST_STRATEGY.md

## Acceptance criteria
- [ ] `ci-go.yml` runs on every pull request and push to `main` (no `paths:` filters, so the check can be required): `gofmt -s` and goimports check, `go vet`, golangci-lint (version pinned), `go mod tidy` drift check, `make test-unit` with `-race`, `make test-contract`, cross-compile `linux/amd64` and `linux/arm64`.
- [ ] `ci-integration.yml` runs `make test-integration` with Docker available (it passes when no integration test exists yet).
- [ ] Every workflow: actions pinned to commit SHAs, top-level `permissions: contents: read`, `concurrency` group, job timeouts, trigger `pull_request` (never `pull_request_target`), no secrets used (SEC-082).
- [ ] `pull_request_template.md` has: card id, gate, SEC-NNN items implemented or affected (SEC-088), test evidence, risks, changelog fragment link.
- [ ] `docs/development/CI.md` lists every required status-check name introduced in M1 and which card adds it; the owner uses it to configure branch protection (OQ-M1-06). Later cards append their own check names in their PR description, not in this file.
- [ ] `make/go.mk` appends `gofmt`/`golangci-lint` targets to `fmt-check` and `lint`. Workflows contain no inline logic beyond calling `make` targets.
- [ ] A deliberately mis-formatted file on a scratch branch fails `ci-go.yml` (evidence linked in the PR).
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-02.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-082
- SEC-088

## Out of scope
- Security scanners (CARD-M1-07).
- Image build (CARD-M1-45).
- Enabling branch protection (owner action).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
