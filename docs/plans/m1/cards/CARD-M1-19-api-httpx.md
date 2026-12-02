# CARD-M1-19: API HTTP helpers: problem writer, request validation, CSRF, cursors, ETag

- **Spec:** SPEC-005 §9 CARD-M1-API-02 (without idempotency and rate limiter)
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-19-api-httpx`
- **Depends on:** [CARD-M1-05](CARD-M1-05-api-toolchain.md), [CARD-M1-10](CARD-M1-10-logging-redact.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 2
- **Labels:** `gate:G1` `milestone:M1` `wave:2` `area:api` `size:M`

## Goal
The shared building blocks every handler uses, driven by the embedded OpenAPI document.

## Owned paths (may modify only these)
- `internal/api/httpx/`
- `docs/change-management/unreleased/CARD-M1-19.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-005 §3.2, §3.5 (error catalogue), D9, D12, D14, D17, §4.2 (`x-onm-problem-types`)
- api/openapi.yaml (`x-onm-problem-types`, `Problem` schema, `X-ONM-Request` header)
- SPEC-004 SEC-005, SEC-018, SEC-023

## Acceptance criteria
- [ ] Problem writer: RFC 9457 `application/problem+json`, `type = urn:onm:problem:<code>`, `status` and `title` taken from `x-onm-problem-types` of the embedded spec; `errors[]` JSON-Pointer field errors; correlation id in the body; no stack traces, SQL or paths (SEC-018). A test fails if a code used in the repository is missing from the catalogue.
- [ ] Request validation middleware using `kin-openapi` `openapi3filter` on the embedded spec: schema failures map to `400 invalid-request` or `422 validation-failed` per SPEC-005 §3.5; `additionalProperties: false` bodies reject unknown members; unsupported media types give `415`. Response validation can be switched on for tests and CI.
- [ ] CSRF check: for cookie-authenticated, non-`GET` requests require header `X-ONM-Request: 1` and a same-origin `Origin`/`Sec-Fetch-Site`; failure is `403 csrf-check-failed`; bearer requests are exempt; `GET` never mutates (SEC-005).
- [ ] Opaque cursor codec (versioned, tamper-evident), `limit` parsing (1–200, default 50), `ETag`/`If-Match` helpers (`428 precondition-required`, `412 precondition-failed`), `Idempotent-Replayed` header constant.
- [ ] Helpers never log or echo request bodies for operations whose schema has `writeOnly` secrets (SEC-023).
- [ ] Tests: table-driven over problem codes; validation fixtures per failure class; CSRF matrix (cookie/bearer × method × header × origin). `go test ./internal/api/httpx/...`. PR cites SEC-005, SEC-018, SEC-023; labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-19.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-005
- SEC-018
- SEC-023

## Out of scope
- Idempotency (CARD-M1-20).
- Rate limiter and its `429` path (M2, OQ-M1-04).
- Authentication and authorisation (CARD-M1-28, -29).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
