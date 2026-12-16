# M1-34 — Authentication handlers

Implements the generated auth API handlers and application wiring for login,
logout, profile, password rotation, step-up authentication, and session
management. Mutating operations use transactional audit writes and rotate or
revoke sessions atomically where applicable.

Validation performed locally:

- `go test ./...`
- `go run ./tools/modlint ./...`

The PostgreSQL-backed vertical integration suite remains CI-only when a test
database is not available locally.
