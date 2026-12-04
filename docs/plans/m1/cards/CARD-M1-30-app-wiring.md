# CARD-M1-30: Application wiring: composition root, middleware chain, start-up checks

- **Spec:** M1 scope; SPEC-005 §3.2; SPEC-001 §4.18
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-30-app-wiring`
- **Depends on:** [CARD-M1-08](CARD-M1-08-web-scaffold.md), [CARD-M1-16](CARD-M1-16-settings.md), [CARD-M1-18](CARD-M1-18-httpserver.md), [CARD-M1-19](CARD-M1-19-api-httpx.md), [CARD-M1-22](CARD-M1-22-audit.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 4 · **on the critical path**
- **Labels:** `gate:G1` `milestone:M1` `wave:4` `area:platform` `size:M` `critical-path`

## Goal
The single place that assembles config, database pools, audit, settings, HTTP server and the generated routers, and the registries that let later cards plug in without editing shared files.

## Owned paths (may modify only these)
- `internal/app/app.go`
- `internal/app/registry.go`
- `internal/app/deps.go`
- `internal/app/apptest/`
- `cmd/onm-server/cmd_serve.go`
- `docs/change-management/unreleased/CARD-M1-30.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-005 §3.2 (request flow order), §3.7
- SPEC-001 §4.18 (migrate under advisory lock at start-up, `--migrate-only`)
- SPEC-004 SEC-001, SEC-013, SEC-073
- internal/api/gen (CARD-M1-05)

## Acceptance criteria
- [ ] `onm-server serve` loads config, connects the three DB pools, applies migrations under the lock (or only that with `--migrate-only`), builds `Deps` (config, logger, pools, audit writer, settings, metrics) and starts the public and management listeners.
- [ ] Registries (all in `registry.go`; later cards add **their own file** named in their owned paths): ordered middleware chain slots (`RegisterMiddleware(order, name, fn)`), handler mounts (`RegisterHandlers(group, func(mux, Deps))`), start-up checks (`RegisterStartupCheck`), start/stop hooks (`RegisterBackground`).
- [ ] The chain order is exactly SPEC-005 §3.2: headers → correlation id → body limit → authn → CSRF → authz/step-up → validation → idempotency → ETag → handler → audit. **Fail closed:** the server refuses to start unless an authenticator and an authorizer are registered, and every non-public operation of the spec resolves to a registered handler or the generated `501` stub.
- [ ] Readiness aggregates registered start-up checks (database reachable, migrations current, partitions present); `/health` is liveness only and returns no version (SEC-001).
- [ ] `apptest` builds the same app in tests with a test database and fake clock/authn so handler cards can run vertical tests before every other card has merged.
- [ ] Mounts `/metrics` on the management listener only (CARD-M1-17).
- [ ] Tests: start-up refusal cases (no authz, route without permission, bad DB); chain order test; mount registry collision test. `go test ./internal/app/...`; integration test starts the app against the test database. PR cites SEC-001, SEC-013; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-30.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-001

## Out of scope
- Handlers (CARD-M1-32…38).
- Authn/authz middleware (CARD-M1-29, -28), vault start-up check (CARD-M1-15).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74) finding 4 (Architect decides before CARD-M1-25 and CARD-M1-30): CARD-M1-09 also has `session.idle_timeout`, `session.absolute_timeout` and `telemetry.update_check`; no document says whether configuration or the setting wins.
- [#74](https://github.com/anhtn1980/opennetmanager/pull/74): bind `settings.AuditSink` to the audit writer and write through the given `tx`.
- [#75](https://github.com/anhtn1980/opennetmanager/pull/75): pass `fs.Sub(web.FS, "dist")` as `Options.UI`; set `Options.Route` if the authentication middleware replaces the request; map `*http.MaxBytesError` to `413 payload-too-large`.
- [#76](https://github.com/anhtn1980/opennetmanager/pull/76) finding 5: the contract-catalogue test does not see the plain problem-code strings of `internal/httpserver`; assert the adapter mapping here.
- [#76](https://github.com/anhtn1980/opennetmanager/pull/76) finding 7: `ValidatorOptions.MaxBodyBytes` is one global value, while `internal/httpserver` has a per-request `BodyLimit`.
- [#76](https://github.com/anhtn1980/opennetmanager/pull/76) finding 10: a 1 MiB unauthenticated body on `login` or `setup` costs up to about 110 MB and the rate limiter is M2; the Reviewer recommends a much smaller limit (for example 64 KiB) on those two routes through `BodyLimit`.
- [#75](https://github.com/anhtn1980/opennetmanager/pull/75) findings 6 to 8 are open with the Architect: no write deadline or connection cap, no shutdown signal for event streams, no client address in the access log.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
