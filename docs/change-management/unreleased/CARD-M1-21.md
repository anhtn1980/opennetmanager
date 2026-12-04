### Added
- `internal/auth/password`: Argon2id password hashing as PHC strings (default
  m=64 MiB, t=3, p=1; settings below m=19 MiB, t=2 are rejected), verification
  with the stored parameters, `NeedsRehash`, and a dummy verification for unknown
  users (SPEC-004 SEC-002, SEC-003).
- Password policy: at least 12 characters, a bundled offline common-password list
  written for this repository (Apache-2.0), and no overlap with the username or
  email address; rejections carry machine-readable reasons for the
  `password-policy` problem.
