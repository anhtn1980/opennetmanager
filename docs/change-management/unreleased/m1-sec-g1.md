# M1 security evidence: branch protection, vulnerability reporting and stream scope (G-1, G-2, G-6)

### Changed
- `docs/security/M1_SEC_EVIDENCE.md`: G-1 updated. The owner turned on branch protection for `main` on 2026-12-18 with the 15 required checks from G-1, enforced for everyone except admins. The review token could not read whether a review is required, which SPEC-004 asks for, so SEC-082 stays partially met until the owner confirms it and decides on the admin bypass.
- G-2 closed: private vulnerability reporting is on (2026-12-18).
- G-6 closed: the owner decided that an API token needs `stream.subscribe` in its `scopes` to open `/api/v1/stream`; only `self` is exempt. `docs/specs/SPEC-005-openapi-v0.md` §3.2 says so. No code change: `internal/authz` and the CARD-40 contract test already work this way.
