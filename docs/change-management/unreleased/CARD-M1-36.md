### Added
- API token handlers (CARD-M1-36): `listOwnTokens`, `createOwnToken`, `revokeOwnToken`, `listAllTokens` and `revokeAnyToken`. `createOwnToken` needs a session with a recent step-up; a request made with a token is refused with `step-up-not-available` (SEC-011).
- The token value appears only in the `201` answer of `createOwnToken`, which carries `Location` and `Cache-Control: no-store`. Lists show the display prefix and never the value; the value is not in audit details, and `createOwnToken` is left out of idempotency storage (SEC-006, SEC-023).
- Scopes must be permissions the owner holds (`422 validation-failed`, `#/body/scopes`); the expiry must be in the future and at most 365 days ahead (`#/body/expires_at`); a name already used by an active token of the same owner is `409 conflict`.
- Owners revoke their own tokens (another user's token answers `404`); holders of `token.manage` list and revoke any token, with `user_id` and `include_revoked` filters and keyset paging. Revoking a revoked token answers `204` and records nothing new.
- Audit with the contract's names, `token.created` and `token.revoked`; details hold the name, the owner and, on creation, the scopes, never the value or its prefix (SEC-040). The card text named these `token.create` and `token.revoke`; the contract was followed.
- Vertical test through the production chain (`go test -tags integration ./internal/api/handlers/tokens/...`) with a canary check of every list answer.

### Known limitations
- Tokens that can perform step-up actions are out of scope (OQ-7).
- The module rules entry for `internal/app/mount_tokens.go` was added by #142.
