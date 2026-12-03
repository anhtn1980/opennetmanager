### Added
- Supply-chain CI gates (`ci-security.yml`, `make security`): govulncheck and osv-scanner with expiring exceptions (`tools/ci/vuln-exceptions.yaml`), a Go and web dependency licence policy (`tools/licenses/policy.yaml`), gitleaks secret scanning with an optional pre-commit hook, and checks for lockfile sync and SHA-pinned actions with declared permissions (SPEC-004 SEC-080, SEC-082, SEC-085).
- `make lint` now includes the pinned-actions check.

### Security
- `SECURITY.md` states the supported versions and the private vulnerability reporting path.
