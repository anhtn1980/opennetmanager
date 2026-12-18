### Added
- `docs/security/M1_SEC_EVIDENCE.md`: the M1 security gate (SEC-089). It lists each of the 33 M1-tagged SEC items with its cards, pull requests, the tests or review that prove it, the CI runs on `main` and a status. 30 items are met, SEC-089 is met once the owner signs off, and SEC-082 (branch protection off) and SEC-088 (#148 without the `gate:G1` label) are partially met. It also reviews the four flows that M1 added after SPEC-004 (the `/metrics` management listener, the setup token on the console, TLS bootstrap and idempotency storage), re-reads RR-01…RR-09 for M1 and lists seven gaps with recommendations (CARD-M1-50).

### Known limitations
- The owner's G1 sign-off, the setup-token expiry question (Q-M1-SEC-1) and the two repository settings (branch protection, private vulnerability reporting) are still open.
- SPEC-004 §3.2 does not yet draw the four new flows; the Architect updates it.
