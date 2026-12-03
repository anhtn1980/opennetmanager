### Added
- Supply-chain CI gates (`ci-security.yml`, `make security`): govulncheck and osv-scanner with expiring exceptions (`tools/ci/vuln-exceptions.yaml`), a Go and web dependency licence policy (`tools/licenses/policy.yaml`), gitleaks secret scanning with an optional pre-commit hook, and checks for lockfile sync and SHA-pinned actions with declared permissions (SPEC-004 SEC-080, SEC-082, SEC-085).
- `make lint` now includes the pinned-actions check.
- Gate rules: a vulnerability without a severity rating fails unless excepted; vulnerability exceptions need an approval and expire within 90 days; a tracked `.gitleaksignore`, an error logged by gitleaks or `.gitattributes` cannot switch the secret scan off (probes run in `make security-secrets`).
- Owner approvals (G1, 2026-12-03): `license-checker` 25.0.1 as a development tool; BlueOak-1.0.0 for the development dependencies `minimatch` 11.0.10 and `@isaacs/nonrecursive-glob-match` 1.1.0 only; `@faker-js/faker` GHSA-qxc2-j82w-r537 accepted until 2027-03-02.

### Security
- `SECURITY.md` states the supported versions and the private vulnerability reporting path.
