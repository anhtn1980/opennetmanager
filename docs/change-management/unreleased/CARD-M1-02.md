### Added
- CI for Go (CARD-M1-02): `ci-go.yml` (format, lint, tidy and generated-code drift, race-enabled unit tests, contract tests, `linux/amd64` and `linux/arm64` builds) and `ci-integration.yml` (integration tests on a runner with Docker), with Actions pinned to commit SHAs and read-only permissions (SEC-082); `make/go.mk`, `.golangci.yml`, a pull-request template citing gate and SEC items (SEC-088) and `docs/development/CI.md` listing the required check names.

### Fixed
- CI follow-up (CARD-M1-02): `go-integration` runs `make go-test-integration` (`-count=1`) so results are never replayed from the Go test cache; each job has its own `setup-go` cache key; every push to `main` has its own concurrency group.
