# M1 security evidence and threat-model review

- **Card:** CARD-M1-50 (SPEC-004 SEC-089, §7 acceptance)
- **Status:** awaiting owner sign-off (G1). This document is the M1 security gate.
- **Reviewed commit:** `main` at `63e0625`, after every other M1 card merged.
- **Reviewer role:** this card reviews; it implements nothing. Gaps go to the owner or the Architect (§4). SPEC-004 is not edited here.

## 1. How the evidence was collected

"Met" below always names a test that ran, or a review of named files. Nothing is marked met on assumption.

**CI runs on the reviewed commit** (push to `main`):

| Workflow | Jobs | Run | Result |
|---|---|---|---|
| ci-go | go-lint, go-test (unit and contract), go-build | [50231895033](https://github.com/anhtn1980/opennetmanager/actions/runs/50231895033) | success |
| ci-integration | go-integration (PostgreSQL 16 via testcontainers) | [50231894896](https://github.com/anhtn1980/opennetmanager/actions/runs/50231894896) | success |
| ci-api | api (OpenAPI lint, codegen, permission list check) | [50231894932](https://github.com/anhtn1980/opennetmanager/actions/runs/50231894932) | success |
| ci-web | web (eslint incl. SEC-020 rule, vitest, build) | [50231894863](https://github.com/anhtn1980/opennetmanager/actions/runs/50231894863) | success |
| ci-security | security-vuln, security-licenses, security-secrets, security-policy | [50231894895](https://github.com/anhtn1980/opennetmanager/actions/runs/50231894895) | success |
| ci-image | image (build, SBOM, image scan, hardening check) | [50231894860](https://github.com/anhtn1980/opennetmanager/actions/runs/50231894860) | success |
| ci-compose | compose (reference deployment up, checks) | [50231894788](https://github.com/anhtn1980/opennetmanager/actions/runs/50231894788) | success |
| ci-proto | proto (buf lint, generated code check, build, test, breaking check) | [50231894892](https://github.com/anhtn1980/opennetmanager/actions/runs/50231894892) | success |
| ci-runbook | runbook (backup, restore and wrong-key smoke test) | [50231895009](https://github.com/anhtn1980/opennetmanager/actions/runs/50231895009) | success |
| ci-e2e | e2e (Playwright on the Compose stack, outbound traffic blocked) | [50231894877](https://github.com/anhtn1980/opennetmanager/actions/runs/50231894877) | success |

**Local run** on `69367c7` (2026-12-17, PostgreSQL 16 local): `go test -count=1 -json` with no tag, `-tags contract` and `-tags integration` over `./...`. All three exited 0; 432 top-level tests passed. One test was skipped: `tools/ci/secretscan TestProbes` needs the gitleaks binary, which the `security-secrets` CI job has. `tools/apigen` is its own Go module and runs in `ci-api`, not in this local run.

Test names below are Go test functions unless marked otherwise. "PR" is the pull request that merged the card.

## 2. M1 SEC items

Status values: **met**, **partially met**, **not met**. 33 items are M1-tagged in SPEC-004 §5.14; two M2 items were only prepared in M1 and are listed at the end.

| SEC | Requirement (short) | Cards (PR) | Evidence | Status |
|---|---|---|---|---|
| SEC-001 | Default-deny authentication except health, login, setup, static UI | 17 (#62), 28 (#116), 29 (#114), 30 (#107, #115), 32 (#129), 40 (#155) | `TestAuthorizationMatrix` (test/contract/authz): every OpenAPI operation without credentials returns 401 `unauthenticated`, except the public ones. `TestRouteWithoutPermission`, `TestMountCollision` (internal/app/apptest): a route outside the OpenAPI groups stops start-up. `TestSystemOperations`: `/health` answers without authentication and without version or detail. `TestManagementHandlerServesOnlyMetrics`, `TestNotMountedOnDefaultMux`: `/metrics` only on the management listener (see §3.1). Runs: ci-go (contract), ci-integration. | met |
| SEC-002 | Argon2id, minimum length 12, offline common-password list, parameters per hash | 14 (#89), 21 (#86), 34 (#119) | `TestParameterFloor`, `TestReasonsHaveMessages` and the rest of internal/auth/password; `TestAuthVertical` (password change and policy errors); `TestTokens` (store keeps parameters per hash). Runs: ci-go, ci-integration. | met |
| SEC-003 | Login throttling per account and IP, generic errors, failures audited | 25 (#110), 34 (#119), 43 (#135) | `TestBackoffIsCappedAndExpires`, `TestVerifierSharesCap`, `TestKnownAndUnknownVerificationTiming`, `TestQueuedAttemptRechecksBackoff` (internal/auth/throttle); `TestAuthVertical` (generic 401, `auth.login.failed` audit, account and address backoff). Runs: ci-go, ci-integration. | met |
| SEC-004 | Session cookie rules, server-side store, rotation, timeouts, list and revoke | 14 (#89), 25 (#110), 29 (#114), 34 (#119), 43 (#135), 48 (#157) | `TestLoginAndRotation`, `TestIndependentDeadlines`, `TestCookieAndStepUp` (internal/auth/session: `__Host-` prefix, HttpOnly, Secure, SameSite=Strict, rotation, idle and absolute deadlines); `TestAuthVertical` (logout and password change end sessions, own sessions list and revoke); `TestUsersVertical` (admin lists and revokes a user's sessions). Playwright `m1-exit.spec.ts` "session expires after the idle timeout" (5 min idle on the real stack). Runs: ci-go, ci-integration, ci-e2e. | met |
| SEC-005 | CSRF on state-changing requests; GET never changes state | 19 (#76), 29 (#114), 41 (#83), 48 (#157) | internal/api/httpx `csrf_test.go` (custom header plus Origin or Sec-Fetch-Site); `TestEveryOperationMatches` (no GET operation changes state); `TestAuthVertical` (cookie POST without the header is refused with `csrf-check-failed`). Playwright: a logout POST with a foreign request shape returns 403 `csrf-check-failed`. Runs: ci-go, ci-integration, ci-e2e. | met |
| SEC-006 | API tokens: 256-bit, hashed, shown once, expiry ≤ 365 d, scoped, last use recorded | 14 (#89), 26 (#112), 29 (#114), 36 (#143) | `TestTokenLifecycle`, `TestCreateRetriesPrefixCollision` (internal/auth/token); `TestTokens` (store: hash only, `last_used_at` and `last_used_ip`); `TestTokensVertical` (shown once, expiry limit, scope ≤ creator, revoke, admin list). Runs: ci-go, ci-integration. | met |
| SEC-007 | No default credentials; one-time setup token; setup disabled afterwards | 27 (#130), 33 (#137) | `TestSetupLifecycle`, `TestNewRequiresDependencies` (internal/auth/setup); `TestSetupVertical`, `TestSetupRegistered`, `TestSetupProblem`. Playwright: setup with the token read from the server log, then normal login. Runs: ci-go, ci-integration, ci-e2e. See §3.2 for the token's lifetime. | met |
| SEC-010 | RBAC from OpenAPI permissions; CI fails without a permission; role-matrix test | 05 (#68), 28 (#116, #117), 35 (#141), 40 (#155) | `TestAuthorizationMatrix` (viewer, operator, admin and token callers × all 48 M1 operations, plus `auth.viewer_export`; matrix kept as the `authz-matrix` artifact of ci-go); `TestPermissionListsMatch`, `TestRulesetPermissions` (tools/apigen, ci-api); `TestSeedRolesMatchPermissionCatalogue`, `TestEffectivePermissions` (internal/authz). Identity reconciliation rules are M2. Runs: ci-go, ci-api. | met |
| SEC-011 | Step-up re-authentication for sensitive operations (password in M1) | 25 (#110), 28 (#116), 34 (#119), 35 (#141), 36 (#143), 40 (#155), 43 (#135) | `TestAuthorizationMatrix` (each step-up operation refused without a recent step-up); `TestCookieAndStepUp`; `TestAuthVertical`, `TestUsersVertical`, `TestTokensVertical`. In M1 the step-up operations that exist are user and role changes, password resets and token creation; credential, scope, plugin and notification operations are M2+ stubs. MFA step-up is M3. Runs: ci-go, ci-integration. | met |
| SEC-012 | Envelope encryption: HKDF KEK, per-secret DEK, AEAD with AAD, `key_id` | 15 (#133) | `TestDeriveKey`, `TestRoundTripAndAudit`, `TestCiphertextIsBoundToItsRow` (AAD mismatch fails), `TestWrongKey`, `TestVerify` (internal/vault). Review: internal/vault imports only `crypto/aes`, `crypto/cipher`, `crypto/hkdf`, `crypto/rand`, `crypto/sha256`; no custom primitives. Runs: ci-go, ci-integration. | met |
| SEC-013 | Master key from a 0400 file or Docker secret; refuse to start otherwise | 09 (#64), 15 (#133), 46 (#151) | `TestLoadMasterKeyFile`, `TestLoadMasterKeyOwner`, `TestLoadMasterKeySources` (file mode and owner checked; an environment key is refused outside dev); `TestVaultStartupCheck`, `TestVaultCanary` (internal/app). Compose: `bootstrap-secrets.sh` writes 0400 secrets owned by the service UID, checked by `deploy/compose/check.sh` in ci-compose. Runs: ci-go, ci-integration, ci-compose. | met |
| SEC-014 | Rotation design (`key_id`); runbook for loss and rotation (tooling M5) | 15 (#133), 47 (#156) | `TestRewrap`, `TestRotate` (internal/vault: `key_id` recorded, DEKs re-wrapped). `docs/runbooks/MASTER_KEY.md` covers loss and the rotation design; restore smoke test checks the same `kek_id` before and after restore and that a wrong key fails `vault verify`. Rotation tooling is M5. Runs: ci-go, ci-runbook. | met (M1 scope) |
| SEC-016 | HTTPS by default, TLS 1.2+, self-signed bootstrap with fingerprint | 18 (#75), 32 (#129) | `TestHTTPSListenerAndTLSVersions`, `TestRedirectListenerNeverServesContent`, `TestGeneratedCertificate`, `TestKeyFileMode`, `TestInterruptedRenewal`, `TestOperatorCertificateAndHSTS`, `TestFingerprintIsLogged`, `TestFingerprintFormat` (internal/httpserver); `TestSystemOperations` (fingerprint in system info, shown on the home page). Runs: ci-go. | met |
| SEC-017 | Security headers (CSP, nosniff, referrer, frame-ancestors) | 18 (#75) | `TestSecurityHeaders` (internal/httpserver): `default-src 'self'; frame-ancestors 'none'`, `nosniff`, `no-referrer` on every response, including errors. Runs: ci-go. | met |
| SEC-018 | OpenAPI request validation, 1 MiB body limit, problem+json without internals | 18 (#75), 19 (#76) | `TestBodyLimit`, `TestBodyLimitOverTLS` (internal/httpserver); `TestRequestValidation`, `TestNestedBodyIsCheap`, `TestBodyTextEncoding`, `TestUnknownCodeAndUnencodableExtension` (internal/api/httpx); `TestPanicRecovery` (no stack trace in the response). Runs: ci-go. | met |
| SEC-020 | Untrusted strings rendered as text only (lint rule) | 08 (#73), 41 (#83), 42 (#90) | Review: `web/eslint.config.js` forbids `dangerouslySetInnerHTML` and `innerHTML`/`outerHTML` assignment (rule messages cite SEC-020), enforced by `npm run lint` in ci-web. `TestBaselineFixtures` (tools/devsim) keeps hostile strings in the simulator fixtures for M2 screens. The M1 UI shows no device data yet. Runs: ci-web, ci-go. | met |
| SEC-021 | No runtime templates, no third-party scripts or fonts | 08 (#73), 42 (#90) | Review: no `https://` reference in `web/index.html` or `web/src` styles and components; fonts and scripts are bundled by Vite into `web/dist`; the CSP `default-src 'self'` (SEC-017) blocks any remote load. Playwright runs the UI with outbound traffic blocked (ci-e2e). | met |
| SEC-023 | No API response contains a secret (canary contract test) | 15 (#133), 19 (#76), 20 (#138), 33 (#137), 35 (#141), 36 (#143), 39 (#153) | `TestSecretPropertiesAreWriteOnly` and the response sweep in test/contract/secrets; `TestSecretCanary`, `TestNoContentAndRedaction` (idempotency); `TestIdempotentOperations` (secret-once operations are not stored); `TestTokensVertical`, `TestUsersVertical`, `TestSetupLifecycle`. The createOwnToken response is checked for the token outside its `token` field, in headers and every other field, in each canary encoding, with `TestTokenOutsideFieldFindsEncodings` as its control (G-7). Runs: ci-go (contract), ci-integration. | met |
| SEC-040 | Audit records for security-relevant actions (events added as features land) | 16 (#74), 22 (#103), 33 (#137), 34 (#119), 35 (#141), 36 (#143), 37 (#145), 38 (#150) | `TestAuthVertical`, `TestUsersVertical`, `TestTokensVertical`, `TestSettingsVertical`, `TestSetupVertical`, `TestJobsVertical`, `TestSitesVertical`, `TestAuditVertical` each assert the audit rows of their operations; `TestRoundTripAndAudit` (vault reads). Runs: ci-integration. | met (M1 events) |
| SEC-041 | Runtime DB role has INSERT/SELECT only on audit | 12 (#72), 22 (#103) | `TestAuditMigrationPrivileges` (UPDATE, DELETE, TRUNCATE refused for the runtime role); `TestFailuresAreIsolated` (internal/platform/partman, purge under the maintenance role); `TestRetentionAnchorsOnlyChainPrefix` (purge writes an anchor record). Runs: ci-integration. | met |
| SEC-042 | Audit hash chain, `audit verify`, retention anchors | 22 (#103), #99 | `TestWriterConcurrentAppendAndRollback` (chain verifies; an edited row gives `ErrBrokenChain`); `TestRetentionAnchorsOnlyChainPrefix` (prefix, interleaved and tampered cases). `onm-server audit verify` runs on a real deployment in the restore smoke test (ci-runbook). External forwarding is M5. | met (M1 scope) |
| SEC-044 | Structured JSON logs, redaction layer, canary tests | 10 (#63), 22 (#103) | `TestNoSecretLeaks`, `TestLogInjection`, `TestLogPanic` (internal/logging); `TestRedactFailsClosed`, `TestSecretFieldNames`, `TestContractSecretFields` and the rest of internal/redact; `TestAccessLog` (internal/httpserver). Runs: ci-go. | met |
| SEC-064 | No telemetry or phone-home by default | 09 (#64), 16 (#74), 48 (#157) | `TestDefaults` (internal/platform/config: every `telemetry.*` key defaults to false). Playwright suite runs with outbound connections from the stack's network rejected; `E2E_REQUIRE_EGRESS=1` in CI proves the probe reached the Internet before the block. Review: no HTTP client in the M1 core. Runs: ci-go, ci-e2e. | met |
| SEC-066 | Backup runbook: encrypted archive, separate master-key export, mode 0600 | 47 (#156) | `docs/runbooks/BACKUP_RESTORE.md` (review fixes in #158: one archive per run, a decryption check before `pg_restore`, same-host restore); `make runbook-smoke` (deploy/test/restore-smoke.sh) runs the runbook's commands: files 0600, the archive does not open without its passphrase, the passphrase is not the master key, restore on a new stack keeps users, vault entries and the audit chain. Runs: ci-runbook. Backup tooling is M5. | met (M1 scope) |
| SEC-073 | Container hardening: non-root, read-only FS, no-new-privileges, caps dropped | 45 (#85), 46 (#151) | `TestDockerfile` (deploy/docker/imagecheck); `deploy/docker/verify.sh` in ci-image; `deploy/compose/check.sh` in ci-compose (user 65532, `read_only`, `cap_drop: [ALL]`, only `NET_RAW` added, `no-new-privileges`). Runs: ci-image, ci-compose. | met |
| SEC-075 | No published Postgres port; generated secrets; separate roles | 04 (#67), 09 (#64), 46 (#151) | `TestAppPoolRefusesPrivilegedRoles`, `TestAppPoolRefusesDDLRights`, `TestMigrationRevokesTemporary`, `TestRoleGrants` (internal/platform/db); `deploy/compose/check.sh` (no published Postgres port, secrets generated at install). Runs: ci-integration, ci-compose. | met |
| SEC-080 | Lockfiles; govulncheck, OSV and license scan block on high/critical | 05 (#68), 06 (#91), 07 (#77), 08 (#73) | `security-vuln` and `security-licenses` jobs; `TestVerdicts`, `TestUnratedUncalledGoAdvisoryFails`, `TestExceptions` (tools/ci/vulngate); `security-lockfiles` (tools/ci/check-lockfiles) in `security-policy`. Runs: ci-security. | met |
| SEC-081 | Base images pinned by digest and minimal | 45 (#85) | `TestDockerfile` (every `FROM` pinned by digest; distroless static runtime); Dependabot `docker` ecosystem in `.github/dependabot.yml` for upstream fixes. Runs: ci-image. | met |
| SEC-082 | Actions pinned to SHAs, read-only token, no fork secrets, branch protection | 02 (#65), 07 (#77) | `TestCheck`, `TestRepositoryWorkflows` (tools/ci/check-actions-pinned) in `security-policy`; review: every workflow has `permissions: contents: read` and none uses `pull_request_target`. Branch protection on `main` is on since 2026-12-18 (GitHub API `branches/main`: `protected: true`), with all 15 required checks from G-1 set to GitHub Actions and enforced for everyone except admins. SPEC-004 also asks for required review; that could not be verified (G-1). | partially met |
| SEC-083 | SBOM for every image build | 45 (#85) | ci-image generates and uploads the SBOM on every build (`make/image.mk`, `deploy/docker/imagecheck`). Runs: ci-image. | met |
| SEC-085 | Secret scanning in CI; fixtures synthetic | 07 (#77), 11 (#92), 49 (#146) | `security-secrets` job (gitleaks over the full history); `.pre-commit-config.yaml` offers the same hook; `TestVerdict` (tools/ci/secretscan); `make fixture-lint` over the simulator fixtures (part of `make lint`). Runs: ci-security, ci-go. | met |
| SEC-088 | G1 for auth, RBAC, sessions, vault, scope and plugin-host PRs, citing SEC items | 02 (#65), 50 | Review of the labels and descriptions of every merged M1 PR (§4). All auth, session, RBAC and vault PRs carry `gate:G1` and cite SEC items. #148 (fixes from the M1 review touching auth and vault) was approved by the owner before merge (the owner chose the fixes and said to merge when CI was green, 2026-12-17); only its label was missing, and was added on 2026-12-18 (G-4). The PR template's Gate section keeps the label reminder. | met |
| SEC-089 | Threat model reviewed at milestone end | 50 | This document: §3 (new flows) and §5 (residual risks). Complete when the owner signs off. | met on sign-off |

**Prepared only (M2 items):**

| SEC | What M1 prepared | Cards (PR) | Evidence |
|---|---|---|---|
| SEC-024 | Secret-free job payloads; canary harness reusable over DB tables | 23 (#131) | `TestSecretsAreRefused` (internal/scheduler/store); `test/canary` package. |
| SEC-033 | Cancel flag and 5 s visibility in the queue | 23 (#131), 38 (#150) | `TestCancel`, `TestRequestCancelTx`, `TestDedupeKey` (scheduler store); `TestJobsVertical`. |

## 3. New flows since SPEC-004

SPEC-004 §3.2 drew the data flows before M1 was planned. M1 added four flows that it does not show. Each is inside trust zone TZ2 or crosses boundary B1.

### 3.1 Management listener for `/metrics` (OQ-M1-02)
- **Flow:** Prometheus-style scraper → `onm-server` port 9100, plain HTTP, no authentication. Not in the OpenAPI contract.
- **Controls:** the handler serves only `/metrics` (`TestManagementHandlerServesOnlyMetrics`) and is not on the default mux (`TestNotMountedOnDefaultMux`); labels come from an allow-list (`TestLabelAllowList`) so no user input or secret becomes a label; Compose never publishes 9100 (comment and check in `deploy/compose`).
- **Threat note:** anything that can reach the container on the Compose networks can read counters such as login failures and request rates. That is information disclosure of low value, and only from inside TZ2. If an operator publishes 9100 by hand, the same data is open to their LAN.
- **Owner decision needed:** none for M1 (OQ-M1-02 already chose this design). Recommendation: keep the default bind as is, and say in INSTALL.md that 9100 must stay unpublished (already stated in the Compose file and the config key's help text).

### 3.2 Setup token on the console (SEC-007)
- **Flow:** on first start with no user, the server prints a one-time token to its log; the operator reads `docker compose logs` and enters it in the setup page (B1).
- **Controls:** only the SHA-256 of the token is stored; a restart replaces it; it works once and setup closes for good in the same transaction that creates the admin (`TestSetupLifecycle`); refused attempts are throttled and audited. The token expires 24 hours after it is issued and a restart issues a new one (`TestSetupTokenExpires`, `TestTokenWithoutExpiryIsRefused`).
- **Threat note:** whoever can read the container logs before setup is done can create the first admin. Log access already implies Docker access on the host (assumption A3). The expiry limits how long a token left in old logs stays usable.
- **Owner decision:** Q-M1-SEC-1 answered on 2026-12-18: expire after 24 hours. Implemented in the setup token expiry PR; INSTALL.md says how to get a new token.

### 3.3 TLS bootstrap (SEC-016, RR-07)
- **Flow:** first start with no operator certificate generates a self-signed key pair in the data volume and logs its SHA-256 fingerprint; the browser connects over B1 and the user must accept the certificate.
- **Controls:** key file mode 0600 (`TestKeyFileMode`); interrupted renewal recovers (`TestInterruptedRenewal`); fingerprint logged even at error level (`TestFingerprintIsLoggedAtErrorLevel`) and shown on the home page; operator certificate via `ONM_TLS_CERT_FILE`/`ONM_TLS_KEY_FILE` turns on HSTS (`TestOperatorCertificateAndHSTS`); INSTALL.md (#156) pushes operators to install their own certificate.
- **Threat note:** the fingerprint on the home page is only visible after login, so it does not help against a first-use interception; the console fingerprint does. This is RR-07, unchanged.
- **Owner decision needed:** none.

### 3.4 Idempotency storage (SEC-023, OQ-M1-03)
- **Flow:** a POST with `Idempotency-Key` stores the first response in `onm.api_idempotency` (TZ2c) per principal for 24 h and replays it.
- **Controls:** a key is bound to the principal and to the SHA-256 of method, path and body (a different body gives 422, `TestMismatchAndScope`); responses of `x-onm-secret-once` operations such as token creation are never stored (`TestIdempotentOperations`); stored bodies pass the redaction layer (`TestNoContentAndRedaction`, `TestSecretCanary`); expired rows are deleted by the maintenance loop (CARD-31, #152). Review findings on stale-key takeover and completion fencing were fixed in #148 (`TestConcurrentIdenticalRequests`).
- **Threat note:** a stored response is a copy of API output in the database for 24 h. It holds no secret, but it widens what a database backup contains by one day of responses.
- **Owner decision needed:** none.

## 4. SEC-088 review of merged M1 PRs

Every M1 card PR touching authentication, sessions, RBAC or the vault (#86, #89, #110, #112, #114, #116, #117, #118, #119, #130, #133, #135, #137, #141, #143) carries `gate:G1` and cites SEC items. G1 approvals came under the owner's standing delegation (ADR-020, #106). Module-boundary rule PRs without a label (#140, #142, #144, #147, #149) change only `tools/modlint/rules.yaml` allow-lists. #148 had no label when it merged, but the owner approved it before merge (2026-12-17: chose the fixes, merge when CI green); the label was added on 2026-12-18 (G-4).

## 5. Residual risks RR-01…RR-09 for M1

| RR | M1 impact |
|---|---|
| RR-01 spoofed UDP syslog and traps | None yet: no syslog or trap listener in M1 (M3). |
| RR-02 SNMP v2c readable on the path | None yet: no SNMP collection in M1 (M2). The simulator uses synthetic communities only. |
| RR-03 SNMPv3 passphrase offline attack | None yet (M2). |
| RR-04 plugin misuses its credentials | None yet: no plugin host in M1 (M4). |
| RR-05 root on the host yields the master key | Unchanged. M1 adds the restore runbook, which tells operators to keep the master-key copy apart from the archive. |
| RR-06 single admin, detective controls only | Unchanged. M1 delivers the audit chain and `audit verify`; the last-admin guard (#141, #148) prevents locking out the only admin. |
| RR-07 self-signed TLS trains users to accept warnings | Present in M1 as designed. Mitigated by the console fingerprint and INSTALL.md (§3.3). |
| RR-08 topology visible to every viewer | None yet: no inventory data in M1. The `export` permission and `auth.viewer_export` setting are in place and tested (`TestAuthorizationMatrix`). |
| RR-09 raw ARP needs host networking | None yet: Compose uses no host networking. |

No residual risk got worse in M1, and no new one is proposed.

## 6. Gaps and open questions

| ID | Gap | Recommendation | Owner |
|---|---|---|---|
| G-1 | Branch protection on `main` was off (SEC-082, OQ-M1-06). | Partly done: the owner turned it on on 2026-12-18. The API shows `protected: true` and these required checks, all from GitHub Actions: go-lint, go-test, go-build, go-integration, api, web, proto, security-vuln, security-licenses, security-secrets, security-policy, image, compose, runbook, e2e; enforcement level `non_admins`, so admins can bypass. The token used for this review cannot read the protection details, so whether a review is required and whether branches must be up to date were not checked. Left: the owner confirms in the rule that a pull request review is required (SPEC-004 SEC-082), and decides whether admins are included or records the admin bypass as an accepted exception. | Owner (repository setting) |
| G-2 | GitHub private vulnerability reporting was off (SPEC-004 Q11, answered "yes"; SEC-090 is M5 but Q11 asked for now). | Closed: the owner turned it on on 2026-12-18 (GitHub API `private-vulnerability-reporting`: `enabled: true`). | Done |
| G-3 | The setup token had no time limit while the server kept running (§3.2). | Closed: the owner chose a 24-hour expiry (Q-M1-SEC-1, 2026-12-18); a restart issues a new token. | Done |
| G-4 | #148 touched auth and vault code without the `gate:G1` label (SEC-088). Its changes were reviewed findings and are covered by tests. | Closed: the owner approved #148 before merge (2026-12-17), which covers the G1 approval; the missing label was added on 2026-12-18, and the PR template's Gate section still asks for it. | Done |
| G-5 | An automated review on #151 claimed that Compose run as a non-root user cannot read the root-owned secrets directory. CI runs the bootstrap with sudo and Compose as the non-root runner, and passes; the claim was not reproduced. | No change; recheck if an operator reports it. | — |
| G-6 | SPEC-005 §3.2 says `self` and `stream.subscribe` are "granted to every authenticated principal", which can be read as exempt from an API token's `scopes`. `internal/authz` exempts only `self`, and the CARD-40 contract test expects that. `/stream` is an M2 stub, so nothing depends on it in M1. | Closed: the owner decided on 2026-12-18 that an API token needs `stream.subscribe` in its `scopes` to open `/api/v1/stream`; only `self` is exempt. SPEC-005 §3.2 now says so, matching `internal/authz` and the CARD-40 test. | Done |
| G-7 | The secrets contract test (CARD-39, #153) drops the new token from its canary set when it reads the create-token response, so an encoded copy of the token in a header or another body field of that response would not be caught. An automated review raised it; no such leak is known. | Closed: the test now scans that response's headers, trailers and every field other than `token` for the token in each canary encoding (plain, hex, URL, JSON, base64, base64url), and `TestTokenOutsideFieldFindsEncodings` proves the check finds planted copies (2026-12-18). | Done |

## 7. Decision needed (G1)

The owner is asked to:
1. Accept this evidence as the M1 security gate (SEC-089), with SEC-082 partially met for the reason in G-1.
2. Q-M1-SEC-1 (setup token expiry): answered on 2026-12-18, 24 hours; done.
3. Repository settings: private vulnerability reporting (G-2) and branch protection with required checks (G-1) were turned on on 2026-12-18. For G-1, confirm that review is required and decide on the admin bypass.
4. G-6 (`stream.subscribe` for API tokens): decided on 2026-12-18, a token needs the scope; done.
