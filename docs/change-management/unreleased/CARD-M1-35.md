### Added
- User administration handlers (CARD-M1-35): `listRoles`, `listUsers`, `createUser`, `getUser`, `updateUser`, `deleteUser`, `replaceUserRoles`, `resetUserPassword`, `listUserSessions` and `revokeUserSessions`. Every operation needs `user.manage`, and every write but `revokeUserSessions` needs a recent step-up (SEC-010, SEC-011). Answers carry `Cache-Control: no-store` and never hold a password, a hash, the failed-login counter or the MFA vault entry (SEC-023).
- `createUser` answers `201` with `Location` and `ETag`. `updateUser`, `deleteUser` and `replaceUserRoles` require a strong `If-Match` that matches the current version; a weak or stale tag is answered `412`, a missing one `428`.
- The last active administrator cannot be disabled, demoted or deleted (`409 last-admin`). The count is taken under the store's advisory lock before and after the change, in the same transaction.
- A role change, a disable, a delete and a password reset (unless `revoke_sessions` is false) end the user's sessions; disable and delete also revoke the user's API tokens. When administrators act on themselves, the current session is rotated and kept, and the others end.
- New and reset passwords go through the password policy (`422 password-policy`); duplicate usernames and e-mail addresses answer `409 conflict` with a pointer to the field.
- Each write is audited with the contract's action names: `user.created`, `user.updated`, `user.deleted`, `user.roles_changed`, `user.password_reset` and `auth.session_revoked` (SEC-040). The card text named some of these differently; the contract was followed.
- Vertical test through the production chain (`go test -tags integration ./internal/api/handlers/users/...`): role catalogue, step-up required, weak password, create, duplicate, filtered and paged lists, sessions, role change ending the target's session, weak and stale `If-Match`, the three last-admin refusals, password reset, revoke, disable, delete and the audit rows.

### Fixed
- Request validation accepted only RFC 4122 UUIDs (versions 1 to 5), so ids issued by the server (version 7) were refused in paths; fixed in #139.

### Known limitations
- Per-site role scoping is not enforced yet (M5).
- The module rules entry for `internal/app/mount_users.go` was added by #140.
