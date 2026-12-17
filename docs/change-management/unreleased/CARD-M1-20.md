### Added
- Idempotency for `POST` (CARD-M1-20, SPEC-005 D13): migration `0008` creates `onm.api_idempotency` (primary key `(principal_key, key)`, index `ix_api_idempotency__expires_at`), and a chain stage after validation and before the handler stores the first response per principal and `Idempotency-Key` for 24 hours. The same request replays it with `Idempotent-Replayed: true`; the same key with another method, path or body answers `422 idempotency-key-mismatch`; a key whose first request is still running answers `409 idempotency-key-in-use`. Keys are scoped per user or per API token, and are at most 128 characters. Request bodies are compared by their JSON value, so key order and white space do not matter.
- Secrets are never stored (SEC-023): stored bodies pass through `internal/redact`, and the operation that returns a secret once (`createOwnToken`, `x-onm-secret-once`) is left out until OQ-M1-03 is answered. A canary test checks that no secret reaches the table.
- `store.DeleteExpired(ctx, now)` deletes expired rows for the maintenance loop (CARD-M1-31). `onm_maint` gets `DELETE` on the table (ADR-018).
- Tests: unit tests of the middleware, and integration tests (`go test -tags integration ./internal/api/idempotency/...`) for the store, the maintenance delete and 16 concurrent identical requests, of which the handler runs exactly once.

### Known limitations
- Only successful (`2xx`) responses with a JSON body or no body are stored. Any other outcome releases the key, so a client may retry a request that failed. Requests without a principal (login, setup) are passed through.
- A replay returns the stored status and body only. Response headers such as `Location` or `ETag` are not stored, because SPEC-001 §4.1 has no column for them.
- A row left in flight by a crash blocks its key with `409` for five minutes, after which a new request takes it over.
- `expires_at` defaults to `now() + 24 hours`, because a column default cannot refer to `created_at`; the store always sets both.
- The module rules entry for `internal/app/chain_idempotency.go` was added by #136.
