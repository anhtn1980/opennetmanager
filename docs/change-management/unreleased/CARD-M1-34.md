### Added
- Authentication handlers (CARD-M1-34): `login`, `logout`, `getMe`, `updateMe`, `changeOwnPassword`, `stepUp`, `listOwnSessions` and `revokeOwnSession`, mounted by `internal/app/mount_auth.go`. Login sets the `__Host-onm_session` cookie and answers a wrong password and an unknown account with the same `login-failed` problem (SEC-003, SEC-004). A password change applies the policy, rotates the current session and ends every other one (SEC-002, SEC-004). Step-up rechecks the password, lasts five minutes and is not available to API tokens (SEC-011). Own sessions are listed by public id only. Every state change, and every refused password check, writes an audit record in the same transaction or right after the refusal (SEC-040).
- `Me` lists the effective permissions from the shared authorization table (CARD-M1-28 follow-up, #117); credential-dependent account changes recheck the verified password under the account lock (CARD-M1-14 follow-up, #118).
- Vertical integration test through the production handler chain (`go test -tags integration ./internal/api/handlers/auth/...`): login → me → step-up → password change → old and other sessions rejected, CSRF refusal on every cookie write, `If-Match` on `updateMe`, session list and revocation, logout, audit records.

### Changed
- `tools/modlint/rules.yaml` allows the imports of `internal/app/mount_auth.go`, as #109 and #113 did for earlier composition files.

### Known limitations
- The vertical test does not import `internal/app/apptest`, `internal/auth/store` or `internal/auth/password`, because the module rules forbid those imports from an API handler package. It seeds the user with SQL and builds the Argon2id hash itself.
