# CARD-M1-18: HTTP server: TLS bootstrap, headers, body limit, correlation id, SPA serving

- **Spec:** SPEC-004 §9 SEC-C6
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-18-httpserver`
- **Depends on:** [CARD-M1-09](CARD-M1-09-config.md), [CARD-M1-10](CARD-M1-10-logging-redact.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 2
- **Labels:** `gate:G1` `milestone:M1` `wave:2` `area:http` `size:M`

## Goal
The transport layer: HTTPS by default with a generated certificate, the hardening headers, the body limit, correlation ids and static serving of the embedded UI.

## Owned paths (may modify only these)
- `internal/httpserver/`
- `docs/change-management/unreleased/CARD-M1-18.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 SEC-016, SEC-017, SEC-018 (limit part), RR-07
- SPEC-005 §3.2 (request flow), D15 (correlation id), A-2 (same origin)
- ADR-009
- ADR-006

## Acceptance criteria
- [ ] HTTPS listener (TLS >= 1.2) and an HTTP listener that only redirects. On first start a self-signed ECDSA P-256 certificate is generated into the data directory (key mode 0600, SAN from config); its SHA-256 fingerprint is logged to the console and exposed to the system handler (`tls_certificate_sha256`). Operator certificate and key paths are supported; HSTS is sent only when an operator certificate is in use (SEC-016).
- [ ] Middleware, in the order documented in the package README (SPEC-005 §3.2): security headers on every response (`Content-Security-Policy: default-src 'self'; frame-ancestors 'none'`, no `unsafe-inline` scripts, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store` on API responses) (SEC-017); correlation id (echo a valid inbound `X-Correlation-ID`, else generate; set on the response and in the `context` for `internal/logging`); body limit 1 MiB default with a per-route override hook, `413` via the injected problem writer (SEC-018); panic recovery; access log with route template, status, duration (no query strings, redacted).
- [ ] Takes injected interfaces (problem writer, `fs.FS` for the UI) so it does not import `internal/api/httpx` or `web`; serves the UI with SPA fallback to `index.html`, long-cache for hashed assets and `no-cache` for `index.html`.
- [ ] Graceful shutdown with a configurable timeout; listener timeouts (read-header, idle) set.
- [ ] Tests: TLS 1.1 handshake refused; HTTP request redirects, never serves content; header table test on 200/404/413/500; certificate fingerprint format; key file mode; oversized body rejected without reading it all; correlation id echo rules; SPA fallback does not serve `/api/*`. `go test ./internal/httpserver/...`.
- [ ] PR cites SEC-016, SEC-017, SEC-018 and is labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-18.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-016
- SEC-017
- SEC-018

## Out of scope
- Request validation, CSRF, problem catalogue (CARD-M1-19).
- Rate limiting (deferred to M2, OQ-M1-04).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
