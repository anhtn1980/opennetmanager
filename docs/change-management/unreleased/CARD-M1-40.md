### Added
- Contract test `test/contract/authz` (build tag `contract`, run by `make test-contract`) proves default deny, the role matrix and step-up over all 121 operations of the contract, M1 and M2 (CARD-M1-40; SEC-001, SEC-010, SEC-011). It calls every operation through the production handler chain as six callers: anonymous, viewer, operator, a stepped-up administrator, an administrator without step-up and a narrow API token (scopes `site.read`, `audit.read`, `user.manage`). The expected outcome of each call is computed from `x-onm-permission`, `x-onm-step-up` and `x-onm-permission-catalogue`, not hard-coded: allowed (any answer other than the four refusals; M2 operations still answer `501` after authorisation), `401`, `403 permission-denied`, `403 step-up-required` or `403 step-up-not-available`.
- With `auth.viewer_export` set to true, viewers pass the `export` permission (SEC-010, ADR-016 OQ-5).
- A mutated copy of the contract (a role removed from `audit.read`, step-up flipped on `listSites`) must not match the server's answers, so the harness cannot pass by accident.
- The result matrix is written as Markdown to the file named by `ONM_AUTHZ_MATRIX_FILE` and printed in the test log.

### Known limitations
- `logout` refuses API tokens with `403 permission-denied` in its handler, although the contract marks it `self` without saying it is session-only. The test lists this in `sessionOnly` and the question is open for the Architect.
- Path parameters are ids that match nothing and writes carry an empty body, so the test shows authorisation, not the success path of each handler.
- Identity-specific rules (M2) are out of scope.
