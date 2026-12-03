# CI workflows and required checks

Written by CARD-M1-02. Rules: [REPO_LAYOUT](REPO_LAYOUT.md), [M1_PLAN §2](../plans/m1/M1_PLAN.md), SPEC-004 SEC-082.

## Workflow rules
- One workflow file per concern; each file has one owning card.
- Triggers: `pull_request` and `push` to `main`; never `pull_request_target`; no `paths:` filters (a required check must always report).
- Top-level `permissions: contents: read`, a `concurrency` group, a `timeout-minutes` on every job, no secrets.
- Third-party actions are pinned to a full commit SHA with the version in a comment.
- Each job has its own `setup-go` cache key; integration tests never use cached test results.
- A newer push to a pull request cancels the older run; every push to `main` runs to completion.
- Steps only call `make` targets. New tests join CI by appending to a Make variable in the card's own fragment.

## Required status checks
The owner copies these names into branch protection for `main` (OQ-M1-06). The check name is the job `name:`.

| Check name | Workflow | Added by | Runs |
|---|---|---|---|
| `go-lint` | `ci-go.yml` | CARD-M1-02 | `make fmt-check`, `lint`, `go-tidy-check`, `gen-check` |
| `go-test` | `ci-go.yml` | CARD-M1-02 | `make go-test-race` (`test-unit` with `-race`), `test-contract` |
| `go-build` | `ci-go.yml` | CARD-M1-02 | `make go-cross` (`linux/amd64`, `linux/arm64`) |
| `go-integration` | `ci-integration.yml` | CARD-M1-02 | `make go-docker-check`, `go-test-integration` (`test-integration` with `-count=1`) |

## Workflows added by other M1 cards
Their check names are announced in each card's PR description (not added here by those cards); the owner extends branch protection as each merges.

| Workflow | Card |
|---|---|
| `ci-api.yml` | CARD-M1-05 |
| `ci-proto.yml` | CARD-M1-06 |
| `ci-security.yml` | CARD-M1-07 |
| `ci-web.yml` | CARD-M1-08 |
| `ci-image.yml` | CARD-M1-45 |
| `ci-compose.yml` | CARD-M1-46 |
| `ci-runbook.yml` | CARD-M1-47 |
| `ci-e2e.yml` | CARD-M1-48 |

## Running the gates locally
Run from a POSIX shell (Git Bash on Windows).

| Command | Notes |
|---|---|
| `make check` | format, lint, unit tests, generated-code drift. The first run builds the pinned `goimports` and `golangci-lint` into `bin/tools/` (needs network, takes a few minutes). |
| `make go-tidy-check` | `go.mod`/`go.sum` drift |
| `make go-test-race` | needs cgo and a C compiler |
| `make test-contract` | `contract` build tag |
| `make test-integration` | `integration` build tag; tests that start containers need Docker; may replay cached results |
| `make go-test-integration` | as above with `-count=1` (what CI runs) |
| `make go-cross` | cross-compile check |

Tool versions are set in `make/go.mk`; `.golangci.yml` holds the linter set. The Go version comes from the `go` line in `go.mod` (latest patch release).
