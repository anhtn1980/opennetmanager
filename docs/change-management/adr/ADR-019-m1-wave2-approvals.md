# ADR-019: Owner approvals during M1 delivery, 2026-12-03 and 2026-12-04

- **Status:** Accepted
- **Date:** 2026-12-04
- **Decision owner:** Project owner

## Context
The Reviewer and implementer sessions for PRs #73, #75, #76, #77 and #79 raised G1 questions: dependencies outside the M1_PLAN §14 allow-list (ADR-017), licence, vulnerability and secret-scan exceptions, and behaviour the specs do not state. The owner answered in chat. This ADR records those answers in the repository.

**Provenance.** The answers reached the implementer, Reviewer and Reporter sessions through the coordinating session. The PR bodies and the entries in `tools/licenses/policy.yaml`, `tools/ci/vuln-exceptions.yaml` and `.gitleaks.toml` quote "Duyệt tất cả" (2026-12-03) and "Duyệt ngoại lệ" (2026-12-04). "Merge theo kế hoạch" (2026-12-04) was relayed to the Reporter only. No session has seen a first-hand record on GitHub (PR #77 re-review, N3). The owner's G1 approval of the pull request that adds this ADR confirms the record.

## Decision

### 2026-12-03 ("Duyệt tất cả"; "Merge theo kế hoạch" on 2026-12-04)

**Dependencies (now listed in M1_PLAN §14)**
- Web development dependencies, not shipped: `@eslint/js`, `typescript-eslint`, `eslint-plugin-i18next`, `@types/react`, `@types/react-dom`, `@types/node` (PR #73).
- `license-checker` 25.0.1 as a development tool (PR #77).

**Exceptions (PR #77)**
- BlueOak-1.0.0: two licence exceptions only, `minimatch` 11.0.10 and `@isaacs/nonrecursive-glob-match` 1.1.0, development dependencies. BlueOak-1.0.0 is not added to `allow`.
- `@faker-js/faker`, GHSA-qxc2-j82w-r537: vulnerability exception until 2027-03-02 (development-only Prism mock).

**Gate rule and delivery**
- A Go advisory without a severity rating fails the scan unless excepted (PR #77).
- The dependency upgrades are a separate pull request (#79, gate G0).

**PR #75 (HTTP server)**
- Accepted, the four choices the spec is silent on: redirects name the HTTPS listen port, with `Options.RedirectPort` as override; an inbound `X-Correlation-ID` is a single header of 1–64 characters of `A–Z a–z 0–9 . _ -`; the generated certificate is valid 825 days and replaced at start once expired; the HTTPS middleware order is headers, correlation id, access log, recovery, body limit.
- Follow-up due before CARD-M1-46: a configuration key for the redirect port.
- The pull request size is accepted without a split.

**PR #76 (API HTTP helpers)**
- The problem `title` is the catalogue `description` for now; the Architect adds short `title` members later.
- Approved behaviour that the spec does not state, to be recorded in SPEC-005 by the Architect:
  - a request matching no contract operation, including a wrong method, gets `404 not-found`;
  - unknown query parameters, repeated scalar parameters, duplicate JSON members and a body on an operation without one get `400 invalid-request`;
  - a missing required `If-Match` gets `428` from the validator, after schema validation;
  - `If-Match: *` and weak tags give `412`;
  - CSRF requires at least one of `Origin` or `Sec-Fetch-Site`, and by default checks any request that carries the session cookie, even with a bearer header;
  - cursors are HMAC-SHA-256 with a 128-bit tag, bound to path and filters, not encrypted.
- The pull request size is accepted without a split; the PR body also records the two `gorilla/mux` lines in `go.sum` as accepted.

**G1 merges:** #73, #75, #76 and #77.

### 2026-12-04 ("Duyệt ngoại lệ")
- One gitleaks allow entry for the placeholder `setup_token` in `internal/api/httpx/validate_test.go`, as committed in PR #77: path and value must both match, and the entry applies only to rule `generic-api-key`. The rule restriction narrows the proposal; without it gitleaks 8.30.1 skips the whole file in `dir` mode.

## Consequences
- Any other new entry in `allow`, `exceptions`, `tools_only`, `tools/ci/vuln-exceptions.yaml` or `.gitleaks.toml` needs its own G1 approval.
- The `faker` exception expires after 2027-03-02 and `security-vuln` then fails. It matches the package and advisory in any lockfile, not only the Prism chain (PR #77, N2).
- A newly published unrated Go advisory, even in a test-only module, turns `security-vuln` red until it is fixed or excepted.
- A version change of either BlueOak package fails `security-licenses` again.

## Follow-up actions
See [NEXT_ACTIONS.md](../../project-management/NEXT_ACTIONS.md): SPEC-005 and `api/openapi.yaml` changes (Architect), the redirect-port key, and the open Reviewer findings copied into the task cards.
