### Added
- `internal/api/httpx`: RFC 9457 problem writer driven by `x-onm-problem-types` of the embedded contract, with field errors and correlation id (SEC-018).
- Request validation middleware (`openapi3filter`) mapping failures to `invalid-request`, `validation-failed`, `unsupported-media-type`, `payload-too-large`, `precondition-required` and `not-found`; unknown and ambiguously repeated query parameters and duplicate JSON members are refused. Response validation can be switched on for tests and CI (SEC-018).
- CSRF check for cookie-authenticated requests: `X-ONM-Request: 1` plus same-origin `Origin`/`Sec-Fetch-Site` (SEC-005).
- Tamper-evident list cursors (HMAC-SHA-256), `limit` parsing, `ETag`/`If-Match` helpers.
- Validation never echoes or logs request values; field pointers of operations with `writeOnly` secrets stop at undeclared names (SEC-023).
