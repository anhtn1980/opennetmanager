# CARD-M1-10: Structured logging, redaction and canary-secret test harness

- **Spec:** SPEC-004 §9 SEC-C5
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-10-logging-redact`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:platform` `size:M`

## Goal
JSON logging with correlation IDs, a shared redaction package used by logs, audit and error paths, and the canary-secret harness reused by later security tests.

## Owned paths (may modify only these)
- `internal/logging/`
- `internal/redact/`
- `test/canary/`
- `docs/change-management/unreleased/CARD-M1-10.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 SEC-044, SEC-024 (harness for M2), §8 (canary tests)
- SPEC-001 §5 (redaction filters, AC-7)
- docs/development/CODING_STANDARDS.md

## Acceptance criteria
- [ ] `internal/logging` wraps `log/slog` (JSON only), adds `correlation_id`, `request_id` and `component` from `context`; untrusted values are always JSON string fields, never concatenated into the message (SEC-044).
- [ ] `internal/redact`: key-based and pattern-based redaction (`password`, `community`, `authKey`, `privKey`, `token`, `secret`, `authorization`, `cookie`, `setup_token`, PEM private-key blocks, `onm_` token prefix) with a `Redact(any)`/`RedactJSON([]byte)` API reused by audit (CARD-M1-22) and problem writers (CARD-M1-19).
- [ ] A panic recovery helper logs a redacted stack and returns a correlation id; stack traces never reach clients.
- [ ] `test/canary`: a package that mints canary secrets, and helpers to scan log buffers, HTTP response bodies and a `pg_dump --data-only` output for them; documented usage for later cards (CARD-M1-39, -15).
- [ ] Tests feed canary secrets through logger fields, error wrapping, `slog.Group`s and panics and assert zero leaks (`go test ./internal/logging/... ./internal/redact/... ./test/canary/...`).
- [ ] Log injection test: CRLF and ANSI sequences in values stay inside a JSON string.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-10.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-044

## Out of scope
- HTTP access-log middleware (CARD-M1-18).
- Audit persistence (CARD-M1-22).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
