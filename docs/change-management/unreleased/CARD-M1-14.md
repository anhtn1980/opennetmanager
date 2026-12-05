## CARD-M1-14: auth tables and auth store

- Added migration `0003_auth_init.sql`: `app_user`, `role` (seeded with `viewer`, `operator`, `admin` as in SPEC-005 §3.3), `user_role`, `auth_identity` (unused until M4), `user_session`, `api_token`, and the foreign key `setting.updated_by → app_user`, with schema snapshots.
- Grants: `onm_readonly` cannot read `password_hash`, `id_hash` or `token_hash`; `onm_app` only reads `role`; `onm_maint` may delete from `user_session`.
- Added `internal/auth/store`: users with soft delete and login counters, role assignments, sessions, API tokens. Session ids and tokens enter the store only as SHA-256 digests (SEC-004, SEC-006); password hashes must be Argon2id PHC strings (SEC-002).
- Consequence: a dump of `app_user`, `user_session` and `api_token` cannot be taken as `onm_readonly`.
- Order: `0003` has a lower number than `0007`, already on `main`; a database migrated with `0007` accepts it only with `ONM_ENV=dev` or `test` (ADR-021).
