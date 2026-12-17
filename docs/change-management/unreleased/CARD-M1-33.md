### Added
- First-run setup handlers (CARD-M1-33): `getSetupStatus` returns only `{"setup_required": …}` and `completeSetup` creates the first administrator from the one-time setup token, logs that administrator in with a session cookie and answers `201` with the principal. Both answers carry `Cache-Control: no-store`, and neither echoes the token nor the password (SEC-007, SEC-023).
- Refusals map to `403 setup-token-invalid`, `410 setup-completed` (also for every attempt after success), `422 password-policy` and `429 rate-limited` with `Retry-After` and `retry_after_seconds`. Refused attempts are throttled with a shared delay that starts at one second and doubles up to a minute, and each one is audited as `setup.failed`; success is audited as `setup.completed` (SEC-040). A refusal whose audit write fails is answered as a server error, so no attempt passes unrecorded.
- The optional `site` member renames seeded site #1 and sets its time zone. The time zone is checked before the token is used, so a typo does not spend it.
- The server prints the setup token to its console on start while setup is required, and stores only its SHA-256 digest. The notice comes from a background hook and not from a startup check, because startup checks also run for readiness.
- Integration test through the production handler chain (`go test -tags integration ./internal/api/handlers/setup/...`): fresh database → status → wrong token → throttled retry → bad time zone → weak password → success → status → `410`, then `getMe` with the new session, the site #1 rename and the audit rows.

### Known limitations
- The site #1 rename runs after the administrator is created and is not in the same transaction. If it fails, setup still succeeds, the failure is logged, and the administrator can rename the site later.
- The module rules entry for `internal/app/mount_setup.go` was added by #136.
