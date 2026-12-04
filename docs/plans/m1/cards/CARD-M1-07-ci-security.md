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

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#77](https://github.com/anhtn1980/opennetmanager/pull/77) N2: the `faker` exception matches package and advisory in any lockfile, including a future production use in `web/`.
- [#77](https://github.com/anhtn1980/opennetmanager/pull/77) N4: `useDefault = true` brings the gitleaks default path allowlist, so both scans skip whole files. Probed as skipped: `package-lock.json`, `go.sum`, binary and PDF names, `prod.gitleaks.toml`, `node_modules/`. Tracked files skipped at review time: `.gitleaks.toml`, the three `package-lock.json` files, `go.mod` and `go.sum` (root and `tools/apigen`). Record as an accepted limitation or add an extra pass.
- [#77](https://github.com/anhtn1980/opennetmanager/pull/77) finding 8: `check-actions-pinned` accepts any `permissions:` value, including `write-all` and job-level escalation.
- [#77](https://github.com/anhtn1980/opennetmanager/pull/77) finding 9: `tools_only` needs no approval but excuses any npm development dependency by name and licence; the `dev` flag it relies on can be stale because `npm ci --dry-run` accepts a move to `dependencies` without a lockfile update.
- [#77](https://github.com/anhtn1980/opennetmanager/pull/77) finding 10: among npm projects only `web/` is licence-scanned.
- [#77](https://github.com/anhtn1980/opennetmanager/pull/77) finding 11: the card says gitleaks runs on every pull request and push; the push trigger is `main` only (as in `docs/development/CI.md`), and there is no scheduled run.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
