# CARD-M1-07: CI: vulnerability, license and secret scans; Actions pinning check

- **Spec:** SPEC-004 §9 SEC-C7
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-07-ci-security`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:ci` `size:M`

## Goal
Add the supply-chain gates: Go and npm vulnerability scans, license policy, secret scanning and a check that workflows pin actions by SHA.

## Owned paths (may modify only these)
- `.github/workflows/ci-security.yml`
- `.gitleaks.toml`
- `.pre-commit-config.yaml`
- `tools/ci/`
- `tools/licenses/`
- `make/security.mk`
- `SECURITY.md`
- `docs/change-management/unreleased/CARD-M1-07.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 §5.13 (SEC-080…083, SEC-085), §9 SEC-C7
- LICENSE-STATUS.md
- docs/development/AGENT_WORKFLOW.md §3 (non-permissive licenses are G1)

## Acceptance criteria
- [ ] `govulncheck ./...` and an OSV scan (`osv-scanner`) of `go.sum`, `web/package-lock.json` and `tools/apigen/package-lock.json` run in CI; high or critical findings fail the job unless listed in `tools/ci/vuln-exceptions.yaml` with reason and expiry (SEC-080).
- [ ] License scan (`go-licenses` for Go, a pinned npm license checker for web) against `tools/licenses/policy.yaml`: allow MIT, BSD-2/3, Apache-2.0, ISC, MPL-2.0 (file-level), 0BSD; anything else fails the job and requires a G1 exception recorded in the policy file. Dev tools that are not linked or shipped (for example golangci-lint) are listed under `tools_only`.
- [ ] `gitleaks` runs in CI on every pull request and push with `.gitleaks.toml` (allowing the documented RFC 5737/3849/7042 fixture values); an optional pre-commit hook config is provided. A planted fake AWS-style key on a scratch branch fails the job (evidence in PR) (SEC-085).
- [ ] `tools/ci/check-actions-pinned` fails when any `uses:` in `.github/workflows/` is not a 40-char SHA or when a workflow lacks `permissions:`; it runs in `ci-security.yml` (SEC-082).
- [ ] Lockfile presence check: `go.sum` and the npm lockfiles must exist and be in sync (SEC-080).
- [ ] `SECURITY.md` is updated only with supported-versions text and the private-vulnerability-reporting path (the owner enables the GitHub setting, OQ-M1-06).
- [ ] Workflow runs on every pull request (no path filter), pinned actions, least privilege, no secrets.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-07.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-080
- SEC-082
- SEC-085

## Out of scope
- SBOM and image scan (CARD-M1-45).
- Signing and provenance (M5, SEC-084).
- Fixture sanitisation lint (CARD-M1-49).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
