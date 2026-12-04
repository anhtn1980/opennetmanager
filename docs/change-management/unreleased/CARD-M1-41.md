# CARD-M1-41: UI API client wrapper and mock fixtures

## Added
- `web/src/api/client/`: typed API client over `openapi-fetch` implementing SPEC-005 §3.8
  (CSRF header `X-ONM-Request`, `Idempotency-Key` on every `POST`, `same-origin` credentials,
  `ApiError` parsed from problem+json, JSON Merge Patch media type on `PATCH`, one shared step-up
  prompt for parallel refusals with a single retry per call, redirect following,
  cursor page iterator). Non-2xx answers reject with `ApiError`.
- `web/src/api/mocks/`: synthetic fixtures and an in-process fake API for the M1 operations
  (setup status, login, me, step-up, system info), for tests and local development.
- Web runtime dependency `openapi-fetch` 0.17.0 (MIT; M1_PLAN §14), which brings
  `openapi-typescript-helpers` 0.1.0 (MIT).
- An abort reaches every phase of a call, including the step-up wait, the retry and the body
  download, also in Node after garbage collection (an aborted call sends no password).

## Security
- SEC-005: the client sends the custom CSRF header on every non-`GET` request.
- SEC-020: server text in `ApiError` is documented as render-as-text-only.
