# M1 security evidence: gaps G-4 and G-7 closed

Owner decision on 2026-12-18 to close G-4 and G-7 of the M1 security evidence.

### Changed
- The secrets contract test now checks the createOwnToken response for the token value outside its `token` field: in headers, trailers and every other body field, in each encoding the canary package searches for (plain, hex, URL, JSON, base64, base64url). Before, it searched those places for the plain value only. `TestTokenOutsideFieldFindsEncodings` plants copies in a header and in other fields, nested or not, and proves each is reported, and that a clean response is not (G-7, SEC-023).
- PR #148 now carries the `gate:G1` label it lacked when it merged. The evidence records that the owner approved #148 before merge, on 2026-12-17 (G-4, SEC-088).
- `docs/security/M1_SEC_EVIDENCE.md`: G-4 and G-7 closed, SEC-088 met, SEC-023 names the new check, and the G1 decision now leaves only SEC-082 partially met.
