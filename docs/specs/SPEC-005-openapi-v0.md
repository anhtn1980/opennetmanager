# SPEC-005: OpenAPI v0 (`api/openapi.yaml`)

- **Status:** Approved (G1, owner, 2026-12-02). Open-question recommendations accepted — see [ADR-016](../change-management/adr/ADR-016-spec-005-decisions.md).
- **Author (role):** Architect agent
- **Approver:** Owner/engineer (G1: OpenAPI contract, auth/RBAC rules)
- **Related ADRs / PRD sections:** ADR-007 (contract-first OpenAPI 3.1, REST + SSE), ADR-008 + amendment (auth, RBAC, vault), ADR-012 (site/collector), ADR-013 (identity), ADR-015 (decisions A–F, C1–C16); PRD §2 (personas), §5 (capability map), §6 (NFRs); SPEC-001 (tables), SPEC-002 §3.6–§3.9 and §4.2 (identity API), SPEC-004 §4 (contract requirements) and SEC-001, 004–007, 010, 011, 018, 019, 023, 024, 030–035, 051, 057, 062.
- **Milestone:** M0.5-07 (last M0.5 spec). Implemented in M1 (platform) and M2 (discovery, inventory, endpoints, topology, identity).
- **Contract files:**
  - [`api/openapi.yaml`](../../api/openapi.yaml): OpenAPI 3.1.0, `info.version` 0.1.0, 95 paths, 121 operations (48 M1, 73 M2), 176 schemas.
  - [`api/.spectral.yaml`](../../api/.spectral.yaml): Spectral ruleset (`spectral:oas` recommended + 12 ONM rules).
- **Date:** 2026-12-02

> All addresses and examples are synthetic (RFC 5737, `00:00:5e:00:53:xx` documentation MACs). No customer data.

## 1. Problem and goal

M1 and M2 start with several implementer agents working in parallel: the Go server, the React UI and the test suites. ADR-007 makes `api/openapi.yaml` the shared contract, but the file does not exist yet. `API_SPECIFICATION.md` lists eight example routes. Without a contract, every agent would invent its own resource shapes, error formats and permission checks, and SEC-010 ("CI fails if an operation lacks a declared permission") could not be enforced.

**Goal:** one validated OpenAPI 3.1 document that:

1. covers every M1 and M2 resource, with request and response schemas that map onto SPEC-001 tables;
2. declares, per operation, the required permission (`x-onm-permission`), whether step-up re-authentication is needed (`x-onm-step-up`) and the milestone (`x-onm-milestone`), so that CI can enforce SEC-010/011;
3. fixes the cross-cutting conventions once: pagination, filtering, sorting, ETags, idempotency, errors, correlation IDs, CSRF, merged-device redirects and SSE;
4. never exposes a secret in a response (SEC-023).

**Measurable outcome:** the M1/M2 API task cards (§9) can be implemented from the YAML without new design questions; the YAML passes Redocly and Spectral with zero findings; the TypeScript client generates and type-checks.

## 2. Scope

### In scope
- **M1:** liveness/readiness, system info, first-run setup, login/logout, current principal, step-up, own sessions and tokens, users and role assignment, admin token list/revoke, settings, audit records (read), jobs and job runs (read, cancel), sites and locations.
- **M2:** discovery scopes, ranges and the authorization attestation; credential profiles (write-only secrets, metadata reads, test); discovery runs; devices, interfaces, components, IP addresses and assignments, VLANs and memberships; FDB/ARP/neighbour sightings; endpoints, attachments and "where is it plugged in"; topology graph and links with evidence and confidence; identity review and operations (SPEC-002 §4.2, ADR-015 B); change history; CSV export; the SSE stream.
- Conventions, error catalogue, permission catalogue, SSE event catalogue, versioning policy, codegen and CI plan.

### Out of scope
- **M3+ resources.** They are listed as reserved paths only (§4.8) and are not in the YAML.
- Any operation that writes to a managed device (M6, G2). Every `PATCH`/`POST` in v0 changes ONM's own database only.
- MFA enrolment and OIDC login (M3–M4); remote collector enrolment (M5).
- The UI design. This spec fixes data and actions only.
- Plugin wire protocol (SPEC-003) and DDL (SPEC-001). Where the API needs a column that SPEC-001 lacks, this spec raises an open question (§10, OQ-1) instead of changing SPEC-001.

## 3. Design

### 3.1 Design choices

| # | Topic | Choice | Why |
|---|---|---|---|
| D1 | Spec authoring | One hand-reviewed `api/openapi.yaml` (single file). Components hold all schemas, parameters, headers and responses. | ADR-007: the YAML is the source of truth. One file keeps codegen and review simple at this size (~9k lines). Splitting into `$ref`'d files can come later with `redocly bundle`. |
| D2 | Paths | `/api/v1/...` with plural kebab-case collections; liveness `/health` and readiness `/ready` sit outside the version prefix. | ADR-007. Health probes are used by Docker and must not change with API versions. |
| D3 | Site scoping | Top-level collections filtered by `site_id` (for example `GET /api/v1/identity/candidates?site_id=…`), not nested under `/sites/{id}`. Every site-scoped schema carries `site_id`. | v1 has one site (ADR-012); multi-site in M5 adds filtering and per-site role checks without moving any path. This deviates from SPEC-002 §4.2's `/sites/{siteId}/identity/candidates` (OQ-8). |
| D4 | Action endpoints | Sub-resource verbs: `POST …/{id}/accept`, `/reject`, `/split`, `/undo`, `/promote`, `/demote`, `/cancel`, `/test`, `/rediscover`, `/clear`. | SPEC-002 proposed `{id}:accept`. Colons inside a path segment break or complicate Go routers (`net/http` patterns, chi) and several generators. The semantics are unchanged (OQ-8). |
| D5 | Identifiers and time | UUID ids (`format: uuid`), RFC 3339 UTC timestamps, `snake_case` members, custom string formats `ip`, `cidr`, `ip-prefix`, `mac` (lower-case colon form). | Matches SPEC-001 §3.2. Generators treat unknown formats as strings. |
| D6 | Nullability | OpenAPI 3.1 `type: [T, 'null']`. Response properties are listed in `required` even when nullable, so clients can tell "null" from "absent". | Predictable generated types. |
| D7 | Strictness | Request bodies are `additionalProperties: false` (SEC-018). Response objects are open: clients must ignore unknown members and unknown enum values (§3.8). | Lets responses grow without a breaking change. |
| D8 | Updates | `PATCH` uses JSON Merge Patch (`application/merge-patch+json`, RFC 7396). Full replacement only where it is natural (`PUT /users/{id}/roles`, `PUT /settings/{key}`). | Small, explicit edits of operator-owned fields. |
| D9 | Pagination | Cursor-based on every list: `limit` (1–200, default 50) and opaque `cursor`; response `{items: [...], page: {next_cursor, limit}}`. No total counts. | ADR-007. Keyset pagination keeps p95 ≤ 300 ms on tier M (PRD §6). Counts on 50k-row tables are expensive; the UI shows "more" instead. |
| D10 | Filtering and sorting | Explicit, documented query parameters per list (for example `vendor`, `role`, `lifecycle_state`, `tag`, `mac`, `ip`, `active`, `include_ended`, `since`, `until`). `sort` takes one key from a per-list enum, with `-` for descending. No generic filter language. | Every filter maps to an index in SPEC-001 §4 and §6. A generic language would allow unindexed, expensive queries (SEC-018, T-09). |
| D11 | Interval rows | Sightings expose `first_seen`, `last_seen`, `ended_at`. Default `active=true` (current facts only); `include_ended=true` adds history. | SPEC-001 §3.3 interval semantics. |
| D12 | Optimistic concurrency | Single-resource `GET` returns a strong `ETag`. `PATCH`, `PUT` and `DELETE` of mutable resources require `If-Match`: missing → `428`, stale → `412`. | Two operators editing the same device must not overwrite each other silently. |
| D13 | Idempotency | `POST` create and action endpoints accept an optional `Idempotency-Key` header. The first response is stored for 24 h per principal and replayed for the same key and body (`Idempotent-Replayed: true`); a different body → `422 idempotency-key-mismatch`; still in flight → `409 idempotency-key-in-use`. The generated UI client always sends one. | Retries of "start discovery" or "accept candidate" after a network error must not run twice. Optional so that `curl` users are not forced to invent keys. Needs storage (OQ-1d). |
| D14 | Errors | RFC 9457 `application/problem+json`. `type` is `urn:onm:problem:<code>`; `code` is a stable enum (33 values) that the UI localizes; `errors[]` carries JSON-Pointer field errors. Extension members for specific codes (`merged_into_id`, `blocking_operation_ids`, `retry_after_seconds`). No stack traces, SQL or paths (SEC-018). | ADR-007. URNs avoid promising a dereferenceable website (OQ-12). |
| D15 | Correlation | Every response carries `X-Correlation-ID` (a valid incoming value is echoed, otherwise generated). The same ID appears in problem bodies, logs, `audit_record.correlation_id` and `job_run.correlation_id`. | ADR-007, PRD §6 operability. |
| D16 | Authentication | Two security schemes: `sessionCookie` (`__Host-onm_session`, SEC-004) for the UI and `bearerToken` (`onm_…` API tokens, SEC-006) for automation. Global `security` applies to every operation; only `x-onm-permission: public` operations override it with `security: []`. | SEC-001 default-deny, checkable by a lint rule. |
| D17 | CSRF | Cookie-authenticated non-`GET` requests must send `X-ONM-Request: 1`; the server also checks `Origin`/`Sec-Fetch-Site`. Bearer requests are exempt. No CSRF token appears in any response. | SEC-005 allows "custom header plus Origin check". A custom header cannot be sent cross-site without a CORS preflight, which the server never grants. It avoids putting a token in responses. |
| D18 | Authorization | Every operation has `x-onm-permission` from a fixed catalogue (§3.3) that is also embedded at the document root as `x-onm-permission-catalogue` with default roles. The server builds its route → permission table from the embedded spec at start-up and refuses to start if a route has none. | SEC-010: one source for the code, the lint rule and the role-matrix test. |
| D19 | Step-up | `x-onm-step-up: true` on 16 operations: every SEC-011 action that exists in M1–M2 (token creation, user and role changes, scope create/change/delete/expand, credential create/update/delete/test) plus two destructive admin actions this spec adds (site delete, device delete). `POST /api/v1/auth/step-up` re-checks the password and marks the session for 5 minutes. Two operations need step-up only for some inputs, enforced server-side and stated in their descriptions: removing an **exclude** range (it expands a scope) and settings keys that raise safety limits. API tokens cannot step up and get `403 step-up-not-available` (OQ-7). | SEC-011. Step-up is a session property; tokens have no interactive user. |
| D20 | Merged devices | Reads (`GET /devices/{id}` and its sub-resources) of a device with `lifecycle_state = merged` return **`307 Temporary Redirect`** with `Location` set to the same path on the final survivor (merge chains are followed) and a `device-merged` problem body (`merged_into_id`, `identity_operation_id`). `?resolve_merged=false` returns the alias row itself. Writes on a merged device return `409 device-merged` and are never redirected. Lists exclude merged devices unless `lifecycle_state=merged` is requested. | SPEC-002 A-4 ("301-style redirect metadata"). `307`, not `301`/`308`, because undo can restore the device; browsers and `fetch` follow it transparently, and the UI sees the new id in the body. Writes must never land on a device the user did not choose (OQ-9). |
| D21 | Secrets | No response schema contains a readable secret (SEC-023). Secret inputs (`password`, `community`, `*_passphrase`, `private_key`, vendor `token`, `setup_token`) are `writeOnly`. Credential reads show `secret_status` (`is_set`, `version`, `rotated_at`) only; no hash or fingerprint of a secret is exposed, because short SNMP communities could be brute-forced from it. The single documented exception is the newly created API token value, returned once and marked `x-onm-secret-once` (SEC-006). | SEC-023, SEC-006. Enforced by two Spectral rules (§4.6). |
| D22 | Untrusted text | Device- and network-sourced strings (sysName, sysDescr, LLDP fields, hostnames, serials, SSIDs, change values) are marked "untrusted text, render as text only" in their descriptions and have length limits. | SEC-020. Gives the UI card a checklist. |
| D23 | Credential test | `POST /credential-profiles/{id}/test` is synchronous and bounded (15 s), not a job. The target must be inside an enabled scope bound to the profile, checked by the same dispatch-layer function as discovery. | SEC-026, SEC-030. `job.kind` has no `credential.test` value, and a person waiting on a form wants an answer, not a job id (OQ-11). |
| D24 | Scope attestation | `GET /discovery-scopes/attestation` returns the localized statement and its `version`. Creating a scope, enabling it, raising its rates, enabling SNMP v2c or adding an include range requires `attestation: {statement_version, accepted: true, acknowledge_public_ranges}`. The server stores the statement text with the user and time (`discovery_scope.attestation`, `authorized_by`, `authorized_at`). | SEC-031, SEC-034. The text shown is the text stored. |
| D25 | Export | `GET /api/v1/exports/{dataset}` streams `text/csv` for eight datasets, reusing the list endpoint's filters through a `filter` query string. Generation metadata (`generated_by`, `generated_at`, `instance`) is in the `X-ONM-Export` header and the filename, not inside the CSV. Cells are formula-neutralized. Row cap 100,000. Audited. | SEC-057, SEC-062, ADR-015 F. Tier S/M exports are small enough for a synchronous stream; an async report job is M3 (`report.generate`). Metadata in a comment row would break spreadsheet imports (OQ-15). |
| D26 | Topology | `GET /api/v1/topology?site_id=&layer=` returns the whole graph (nodes + links) in one response, with `min_confidence`, `include_inferred`, `include_unknown`, `as_of`, and `device_id`+`depth` neighbourhood filters, an opaque `version`, and `truncated` beyond 5,000 nodes / 20,000 links. Links carry `method`, `confidence`, `is_observed` and `evidence[]`. `/topology/links` is the paged list for review screens. | The map needs the whole graph at once; tier M fits. QA-006: inferred links are distinguishable. |
| D27 | "Where is it plugged in" | `GET /api/v1/locate?mac=|ip=|hostname=` returns typed matches (`endpoint`, `device_interface`, `address_only`) with the current attachment, its method, confidence and evidence. Endpoint and attachment history are separate paged lists. | PRD §5 Endpoints; SPEC-002 §3.9 (a MAC owned by a device interface is not an endpoint). |
| D28 | Identity "Defer" | Not in the API. SPEC-002 §3.6.3 lists "Defer" as a review action, but SPEC-001 has no state for it; v0 treats it as a UI-only "skip for now" (OQ-6). | No silent schema change. |
| D29 | Roles | Roles stay the three seeded roles (ADR-008). `export` for viewers (ADR-015 F, "assignable to viewers") is proposed as the boolean setting `auth.viewer_export` (default `false`) instead of per-user grants (OQ-5). | Roles are not user-editable in v1 (SPEC-001 §4.3). |
| D30 | Read-only guarantee | No operation writes to a device. `rediscover` and credential `test` are read-only probes through the scope-checked dispatcher. Device `PATCH` edits operator-owned ONM fields only. | AGENTS.md, ADR-015, SEC-070…072. |

### 3.2 Request flow (server side)

```
request ─► TLS ─► security headers (SEC-017) ─► correlation id ─► body limit (1 MiB, SEC-018)
        ─► authenticate (cookie | bearer)  ── none and op not public ──► 401 unauthenticated
        ─► CSRF check (cookie + non-GET)    ── fail ──────────────────► 403 csrf-check-failed
        ─► rate limit (per session/token)   ── over ──────────────────► 429 rate-limited
        ─► authorize: x-onm-permission ∈ effective permissions ─ no ─► 403 permission-denied
        ─► step-up: x-onm-step-up && session.step_up_until < now ────► 403 step-up-required
        ─► validate request against OpenAPI schema ─ fail ───────────► 400 invalid-request / 422 validation-failed
        ─► idempotency lookup (Idempotency-Key) ─ replay ─────────────► stored response
        ─► If-Match check (PATCH/PUT/DELETE) ─ missing/stale ────────► 428 / 412
        ─► handler (module service) ─► audit record (x-onm-audit) ─► response (+ETag, X-Correlation-ID)
```

Effective permissions = union of the user's role permissions (site-scoped from M5), plus `export` for viewers when `auth.viewer_export` is on; for an API token, intersected with the token's `scopes`. `self` and `stream.subscribe` are granted to every authenticated user. An API token always has `self`, whatever its `scopes`; it has `stream.subscribe` only when `stream.subscribe` is in its `scopes` (owner decision, 2026-12-18, M1 security evidence G-6).

### 3.3 Permission catalogue and matrix

Permission keys follow `<area>.<verb>`. They share a few strings with plugin capability keys (for example `inventory.read`, SPEC-001 §4.12), but they live in a different namespace: capabilities describe what a plugin can collect, permissions describe what a person may do through the API.

| Permission | viewer | operator | admin | Meaning |
|---|:-:|:-:|:-:|---|
| `public` | — | — | — | No authentication (5 operations). |
| `self` | ✓ | ✓ | ✓ | Own account, sessions and tokens; role catalogue; system info. |
| `stream.subscribe` | ✓ | ✓ | ✓ | Open the SSE stream (each event still filtered). |
| `site.read` | ✓ | ✓ | ✓ | Sites and locations. |
| `job.read` | ✓ | ✓ | ✓ | Jobs and job runs, discovery runs. |
| `inventory.read` | ✓ | ✓ | ✓ | Devices, interfaces, components, addresses, VLANs, FDB/ARP/neighbour sightings. |
| `endpoints.read` | ✓ | ✓ | ✓ | Endpoints, attachments, locate. |
| `topology.read` | ✓ | ✓ | ✓ | Topology graph and links. |
| `history.read` | ✓ | ✓ | ✓ | Change history. |
| `identity.read` | ✓ | ✓ | ✓ | Identifiers, decisions, candidates, operations, blocklist, constraints. |
| `export` | setting | ✓ | ✓ | CSV export (ADR-015 F; viewers via `auth.viewer_export`). |
| `settings.read` | | ✓ | ✓ | Read settings. |
| `job.cancel` | | ✓ | ✓ | Cancel job runs (SEC-033). |
| `discovery.read` | | ✓ | ✓ | Read scopes and ranges. |
| `discovery.run` | | ✓ | ✓ | Start discovery on existing enabled scopes; rediscover a device (SEC-035). |
| `inventory.edit` | | ✓ | ✓ | Edit device name, location, role, tags, lifecycle (ONM data only). |
| `endpoints.edit` | | ✓ | ✓ | Edit endpoint label, tags, pinning. |
| `identity.review` | | ✓ | ✓ | Accept/reject candidates; manual promote (ADR-015 B). |
| `site.manage` | | | ✓ | Create, change, delete sites and locations. |
| `user.manage` | | | ✓ | Users, role assignments, their sessions, password reset. |
| `token.manage` | | | ✓ | List and revoke every user's tokens. |
| `settings.manage` | | | ✓ | Change settings. |
| `audit.read` | | | ✓ | Read audit records. |
| `discovery.manage` | | | ✓ | Scopes and ranges (SEC-035). |
| `credential.read` | | | ✓ | Credential profile metadata. |
| `credential.manage` | | | ✓ | Create, change, delete, test credential profiles. |
| `inventory.delete` | | | ✓ | Soft-delete a device. |
| `identity.admin` | | | ✓ | Split, undo, demote, pin/unpin, ambiguity, blocklist, constraints (ADR-015 B). |

**Role × operation group** (✓ allowed, **S** = also needs step-up, — = denied):

| Operation group | Example operations | viewer | operator | admin |
|---|---|:-:|:-:|:-:|
| Health, readiness, setup, login | `getHealth`, `completeSetup`, `login` | public | public | public |
| Own profile, sessions, password, step-up | `getMe`, `updateMe`, `stepUp`, `revokeOwnSession` | ✓ | ✓ | ✓ |
| Own API tokens | `createOwnToken` (S), `revokeOwnToken` | ✓ / S | ✓ / S | ✓ / S |
| Users, roles, password reset, user sessions | `createUser` (S), `replaceUserRoles` (S) | — | — | ✓ / S |
| All users' tokens | `listAllTokens`, `revokeAnyToken` | — | — | ✓ |
| Settings | `listSettings` / `updateSetting` | — | read | ✓ |
| Audit records | `listAuditRecords` | — | — | ✓ |
| Jobs and runs (read) | `listJobRuns`, `listDiscoveryJobs` | ✓ | ✓ | ✓ |
| Cancel a run | `cancelJobRun` | — | ✓ | ✓ |
| Sites and locations | `listSites` / `createSite`, `deleteSite` (S) | read | read | ✓ / S |
| Discovery scopes and ranges | `listDiscoveryScopes` / `createDiscoveryScope` (S) | — | read | ✓ / S |
| Start discovery, rediscover device | `startDiscoveryJob`, `rediscoverDevice` | — | ✓ | ✓ |
| Credential profiles | `getCredentialProfile` / `createCredentialProfile` (S), `testCredentialProfile` (S) | — | — | ✓ / S |
| Inventory and sightings (read) | `listDevices`, `listInterfaces`, `listFdbEntries`, `listVlans` | ✓ | ✓ | ✓ |
| Inventory edit | `updateDevice` | — | ✓ | ✓ |
| Device delete | `deleteDevice` (S) | — | — | S |
| Endpoints and locate (read) | `listEndpoints`, `locate` | ✓ | ✓ | ✓ |
| Endpoint edit | `updateEndpoint` | — | ✓ | ✓ |
| Topology | `getTopology`, `listTopologyLinks` | ✓ | ✓ | ✓ |
| Change history | `listChangeRecords`, `listDeviceHistory` | ✓ | ✓ | ✓ |
| Identity read | `listIdentityCandidates`, `getDeviceIdentity` | ✓ | ✓ | ✓ |
| Identity review | `acceptIdentityCandidate`, `rejectIdentityCandidate`, `promoteEndpoint` | — | ✓ | ✓ |
| Identity admin | `splitDevice`, `undoIdentityOperation`, `demoteDevice`, `updateIdentifier`, blocklist, constraints | — | — | ✓ |
| CSV export | `exportDataset` | setting | ✓ | ✓ |
| SSE stream | `openEventStream` | ✓ | ✓ | ✓ |

Operation counts per permission (from the YAML): `inventory.read` 18, `self` 12, `user.manage` 9, `identity.read` 9, `identity.admin` 8, `job.read` 6, `site.manage` 6, `public` 5, `discovery.manage` 5, `endpoints.read` 5, `site.read` 4, `discovery.read` 4, `credential.manage` 4, `history.read` 3, `topology.read` 3, `identity.review` 3, and 1–2 for each of the rest.

### 3.4 SSE design

- **Endpoint:** `GET /api/v1/stream` (`text/event-stream`), permission `stream.subscribe`. Same authentication as the API: the cookie for the UI's `EventSource`, a bearer token for automation.
- **Framing:** each event is `id: <epoch>-<seq>`, `event: <type>`, `data: <StreamEvent JSON>` on one line. The envelope `StreamEvent` is `{id, type, occurred_at, site_id, correlation_id, data}`; `data` is one of the `Ev*` schemas. `retry: 5000` once; heartbeat comment `: ping` every 15 s.
- **Filtering:** `topics=job,inventory,endpoint,topology,identity` (default: all permitted) and `site_id`. Each event type has its own permission (`x-onm-events` on the operation). The hub delivers an event only if the principal holds it. When a user's roles change or a token is revoked, the hub re-evaluates: it sends `stream.resync` (roles changed) or `session.revoked` and closes the stream (SEC-019).
- **Resume:** the hub keeps an in-memory ring of the last 5 minutes or 10,000 events. `Last-Event-ID` replays from the ring; outside it, or after a server restart (the `<epoch>` prefix changed), the first event is `stream.resync` and the client refetches what it shows. The stream is a change **notification**, not a source of truth: payloads carry ids and small summaries, and the UI refetches entities through the REST API.
- **Limits:** at most 5 concurrent streams per user (`429` beyond); `job_run.updated` throttled to ≤ 1 per run per second; entity batches ≤ 500 ids per event (SEC-019, T-09). No secrets and no credential values in any event (SEC-024).
- **Single process:** v1 runs one `onm-server` process, so the hub is in memory. Publishers call a `stream.Publisher` interface after their transaction commits. A multi-instance deployment (not planned before M5) would need `LISTEN/NOTIFY` fan-out; the envelope already allows it.

| Event type | Permission | Data schema | When |
|---|---|---|---|
| `stream.hello` | `stream.subscribe` | `EvStreamHello` | First event of every connection. |
| `stream.resync` | `stream.subscribe` | `EvStreamResync` | Replay not possible, server restarted, or permissions changed. |
| `session.revoked` | `self` | `EvSessionRevoked` | The session ended; the stream closes. |
| `job_run.updated` | `job.read` | `EvJobRun` | Status or progress of a run (discovery progress). |
| `inventory.changed` | `inventory.read` | `EvEntitiesChanged` | Devices, interfaces, components, addresses, VLANs changed (batched per reconcile cycle). |
| `endpoint.changed` | `endpoints.read` | `EvEntitiesChanged` | Endpoints or attachments changed. |
| `topology.changed` | `topology.read` | `EvTopologyChanged` | Links opened, closed or updated; new graph `version`. |
| `identity.candidate.opened` / `.updated` | `identity.read` | `EvIdentityCandidate` | Candidate created; score or status changed. Carries `open_count` for the badge (SPEC-002 §3.6.3). |
| `identity.device.merged` / `.split` / `.replaced` / `.relocated` | `identity.read` | `EvIdentityOperation` | Identity operation applied (SPEC-002 §4.2). |
| `identity.operation.undone` | `identity.read` | `EvIdentityOperation` | An operation was undone. |
| `endpoint.promoted` / `endpoint.demoted` | `identity.read` | `EvIdentityOperation` | Promotion or demotion. |
| `identity.strong_id_changed` | `identity.read` | `EvStrongIdChanged` | Security event SEC-039 / C14. In M2 it is SSE plus audit; the `event` row (`event_id`) exists from M3. |

M3 adds `alert.*` and `event.created`; their names are reserved.

### 3.5 Error handling

The problem catalogue is the `code` enum of the `Problem` schema and the root extension `x-onm-problem-types` (code → status, type URI, description). Shared response components (`BadRequest`, `Unauthenticated`, `Forbidden`, `NotFound`, `Conflict`, `DeviceMergedConflict`, `UndoBlocked`, `PreconditionFailed`, `PreconditionRequired`, `PayloadTooLarge`, `UnsupportedMediaType`, `UnprocessableContent`, `Gone`, `TooManyRequests`, `InternalError`, `ServiceUnavailable`, `DeviceMergedRedirect`) list the codes each one can carry.

| Status | Codes |
|---|---|
| 400 | `invalid-request` |
| 401 | `unauthenticated`, `login-failed` (generic, no user enumeration, SEC-003) |
| 403 | `permission-denied`, `step-up-required`, `step-up-not-available`, `csrf-check-failed`, `setup-token-invalid` |
| 404 | `not-found` (also used when the principal may not see the resource, to avoid IDOR probing) |
| 409 | `conflict`, `device-merged`, `undo-blocked`, `demote-blocked`, `candidate-not-open`, `idempotency-key-in-use`, `last-admin`, `job-not-cancellable` |
| 410 | `setup-completed` |
| 412 / 428 | `precondition-failed` / `precondition-required` |
| 413 / 415 | `payload-too-large` / `unsupported-media-type` |
| 422 | `validation-failed`, `idempotency-key-mismatch`, `scope-limit-exceeded`, `scope-range-denied`, `attestation-required`, `target-out-of-scope`, `scope-disabled`, `password-policy` |
| 429 | `rate-limited` (+ `Retry-After`) |
| 500 / 503 | `internal-error` / `service-unavailable` |

### 3.6 Versioning and breaking-change policy

- **Two version numbers.** The path major (`/api/v1`) changes only for a breaking change after the first public release. `info.version` is the contract's semver: `0.x` until the first tagged release (G2), then `1.y.z`.
- **Before the first release (M1–M5, `0.x`).** There are no external clients. A breaking change stays in `/api/v1`, bumps the minor version, needs G1 approval (AGENT_WORKFLOW §3) and a CHANGELOG entry, and regenerates the server and client in the same PR.
- **After the first release.** A breaking change needs `/api/v2`, G1 approval, and at least 6 months or one minor release in which both versions are served. Deprecated operations get `deprecated: true` and the `Deprecation` (RFC 9745) and `Sunset` (RFC 8594) headers.
- **Non-breaking (minor or patch):** new paths, operations or optional query parameters; new optional request members; new response members; new enum values **in responses** and new SSE event types (clients must tolerate unknown values and ignore unknown events); new problem codes; looser validation; new step-up-free permissions for an operation that was previously admin-only.
- **Breaking:** removing or renaming a path, member, parameter or enum value; changing a type or format; making something required; tightening validation; changing semantics or status codes; moving an operation to a stricter permission or adding step-up. **Exception:** a security fix may tighten a permission without a new major version, with G1 approval and a CHANGELOG security note.
- **Enforcement:** CI runs `oasdiff breaking` against the base branch. A breaking diff fails the job unless the PR carries the `gate:G1` label and the `info.version` bump.

### 3.7 Codegen and CI plan

| Piece | Tool (license) | Output | Notes |
|---|---|---|---|
| Lint | Spectral CLI (Apache-2.0) with `api/.spectral.yaml`; Redocly CLI (MIT) `recommended` | — | Both run in CI with zero warnings allowed. |
| Go server | `oapi-codegen` v2 (Apache-2.0), `strict-server` + `net/http` (Go 1.22+ patterns), `embedded-spec` | `internal/api/gen/` (types, server interface, embedded spec) | **Risk R1:** oapi-codegen's OpenAPI 3.1 support is incomplete. Card API-01 spikes it; the planned fallback is to down-convert the spec to 3.0.3 in the build (`@apiture/openapi-down-convert`, MIT) before generation. The spec avoids 3.1-only constructs other than `type: [T, 'null']`, `const`, `examples` and `info.summary`/`license.identifier`, which the down-converter handles. Not verified in this session (no Go toolchain here). |
| Request/response validation | `kin-openapi` `openapi3filter` (MIT) on the embedded (down-converted if needed) spec | middleware | Request validation always on (SEC-018); response validation on in tests and CI only. |
| TS client | `openapi-typescript` (MIT) + `openapi-fetch` (MIT) | `web/src/api/gen/schema.d.ts` + a thin hand-written wrapper (`X-ONM-Request`, `Idempotency-Key`, problem parsing, cursor iteration) | Verified in this session: generation succeeds and `tsc --strict` passes (§8). |
| Mock server | Prism (Apache-2.0) | — | Lets UI cards start before the backend (ADR-007). |
| Drift check | `make api-gen && git diff --exit-code internal/api/gen web/src/api/gen` | — | Fails if generated code was not regenerated or was edited by hand. |
| Breaking-change check | `oasdiff` (Apache-2.0) | — | §3.6. |
| Permission enforcement | Go test that loads the embedded spec: every route registered in the router has `x-onm-permission`; the router has no route that is absent from the spec | — | SEC-010 "CI fails if an operation lacks a declared permission". |
| Role-matrix test | Table-driven integration test: viewer, operator, admin, admin-without-step-up and a narrow token × every operation; expected allow/deny computed from `x-onm-permission-catalogue` and `x-onm-step-up` | — | SEC-010, SEC-011. |
| Unauthenticated test | Every non-public operation returns `401` without credentials | — | SEC-001. |
| Secret canary test | Fixtures with canary secrets; every response of every operation is scanned for them | — | SEC-023, SEC-024. |

All tools are permissive-licensed dev dependencies and do not ship in the image.

### 3.8 Client rules (documented for UI and automation)

1. Ignore unknown response members, enum values and SSE event types.
2. Always send `X-ONM-Request: 1` on non-`GET` requests when using the cookie.
3. Send `Idempotency-Key` on every `POST`.
4. Treat `next_cursor` as opaque; do not change filters while paging.
5. Follow `307` for merged devices and show "this device was merged into …".
6. On `403 step-up-required`, prompt for the password, call `POST /auth/step-up`, retry once.
7. Render every string marked untrusted as text only (SEC-020).

## 4. Contracts

### 4.1 Files
- [`api/openapi.yaml`](../../api/openapi.yaml): the contract.
- [`api/.spectral.yaml`](../../api/.spectral.yaml): the ruleset (§4.6).

### 4.2 Root extensions
| Extension | Content | Consumer |
|---|---|---|
| `x-onm-permission-catalogue` | permission → `{roles, description}` | authz middleware, role-matrix test, docs |
| `x-onm-problem-types` | code → `{status, type, description}` | problem writer, UI i18n keys |
| `x-onm-reserved-paths` | M3+ path prefixes (§4.8) | reviewers; no handler may use them early |

### 4.3 Operation extensions
| Extension | Values | Rule |
|---|---|---|
| `x-onm-permission` | a catalogue key | required on every operation |
| `x-onm-step-up` | boolean | required; `false` on every `GET` |
| `x-onm-milestone` | `M1` / `M2` | required |
| `x-onm-audit` | audit action(s) written | on every state-changing operation that SEC-040 covers |
| `x-onm-events` | `[{type, permission, data, description}]` | on `GET /api/v1/stream` |
| `x-onm-secret-once` (schema) | `true` | only `ApiTokenCreated.token` |

### 4.4 Resource → table mapping (SPEC-001)

API schemas are DTOs; they may add computed members and hide internal columns.

| API resource / schema | Paths | SPEC-001 table(s) | Notes |
|---|---|---|---|
| `Health`, `Readiness`, `SystemInfo` | `/health`, `/ready`, `/api/v1/system/info` | — (`setting` for `instance_id`) | No version in `/health` (SEC-001). |
| `SetupStatus`, `SetupRequest` | `/api/v1/setup` | `app_user`, `user_role`, `site` (#1), `setting` (setup flag) | One-time; `410` afterwards (SEC-007). |
| `Me`, `SessionInfo`, `Session` | `/api/v1/auth/*` | `user_session`, `app_user`, `user_role` | Public session id = base64url(`id_hash`). `step_up_until` needs a column (OQ-1a). |
| `User`, `RoleAssignment`, `Role` | `/api/v1/users*`, `/api/v1/roles` | `app_user`, `user_role`, `role` | `password_hash`, `mfa_vault_entry_id`, `failed_logins` are never exposed. |
| `ApiToken`, `ApiTokenCreated` | `/api/v1/auth/tokens*`, `/api/v1/api-tokens*` | `api_token` | `token_hash` never exposed; `last_used_ip` needs a column (OQ-1b). |
| `Setting` | `/api/v1/settings*` | `setting` | Value schema from code. |
| `AuditRecord` | `/api/v1/audit-records*` | `audit_record` | `hash`/`prev_hash` hex-encoded. Read-only. |
| `Job`, `JobRun` | `/api/v1/jobs*`, `/api/v1/job-runs*`, `/api/v1/discovery-jobs*` | `job`, `job_run` | `lease_*`, `dedupe_key` hidden; `cancel_requested` needs a column (OQ-1c). |
| `Site`, `Location` | `/api/v1/sites*`, `/api/v1/locations*` | `site`, `location` | `Location.path` computed. |
| `DiscoveryScope`, `ScopeRange`, `ScopeAuthorization`, `AttestationStatement` | `/api/v1/discovery-scopes*` | `discovery_scope`, `discovery_scope_range`, `discovery_scope_credential`, `job` (schedule) | `schedule` ↔ a `job` row of kind `discovery.scope`. `allow_snmp_v2c`, public-range acknowledgement and statement version need columns (OQ-1e). |
| `CredentialProfile`, `CredentialSecretInput`, `CredentialSecretStatus` | `/api/v1/credential-profiles*` | `credential_profile`, `vault_entry` (version, rotated_at only), `discovery_scope_credential`, `device_credential` | Ciphertext, DEK, nonce never leave the vault module. |
| `DiscoveryJobCreate` → `JobRun` | `POST /api/v1/discovery-jobs` | `job_run` (kind `discovery.scope`) | Audit per SEC-034. |
| `Device`, `DeviceSummary`, `DeviceUpdate` | `/api/v1/devices*` | `device` (+ `identity_candidate` for `identity_pending`, `interface` count) | `row_version` drives the `ETag`. `last_observation_id` hidden (source shown instead). |
| `DeviceComponent` | `/api/v1/devices/{id}/components` | `device_component` | |
| `Interface`, `InterfaceVlan` | `/api/v1/interfaces*`, `/api/v1/devices/{id}/interfaces`, `/api/v1/vlans/{id}/members` | `interface`, `interface_vlan` | `is_uplink` computed from `topology_link`. |
| `IpAddress`, `AddressAssignment`, `AddressHolder` | `/api/v1/ip-addresses*`, `/api/v1/address-assignments`, `/api/v1/devices/{id}/addresses`, `/api/v1/endpoints/{id}/addresses` | `ip_address`, `address_assignment` | Holder = interface **or** endpoint (C16). |
| `Vlan`, `DeviceVlan` | `/api/v1/vlans*`, `/api/v1/devices/{id}/vlans` | `vlan`, `device_vlan`, `interface_vlan` (counts) | `l2_domain` = `''` in v1 (A-8). |
| `FdbEntry`, `ArpEntry`, `Neighbor` | `/api/v1/fdb-entries`, `/api/v1/arp-entries`, `/api/v1/neighbors` | `fdb_entry`, `arp_entry`, `neighbor` | Interval rows. |
| `Endpoint`, `EndpointAttachment`, `LocateResult` | `/api/v1/endpoints*`, `/api/v1/locate` | `endpoint`, `endpoint_attachment`, `address_assignment`, `oui_vendor`, `interface` (MAC owner) | `is_observed` derived from `method`. |
| `TopologyGraph`, `TopologyNode`, `TopologyLink`, `EvidenceRef` | `/api/v1/topology*` | `topology_link`, `ip_prefix`, `device`, `neighbor`/`fdb_entry` (evidence) | Unknown nodes from `b_label`. `available=false` once evidence expired. |
| `IdentityCandidate`, `CandidateAcceptRequest`, `CandidateRejectRequest` | `/api/v1/identity/candidates*` | `identity_candidate`, `identity_constraint` (reject), `identity_operation` (accept) | |
| `DeviceIdentity`, `DeviceIdentifier`, `IdentifierUpdate` | `/api/v1/devices/{id}/identity`, `/api/v1/identity/identifiers/{id}` | `device_identifier`, `identifier_ambiguity`, `identity_decision`, `identity_operation`, `identity_constraint` | |
| `IdentityOperation`, `SplitRequest`, `UndoRequest`, `PromoteRequest`, `DemoteRequest` | `/api/v1/identity/operations*`, `/api/v1/devices/{id}/split`, `/demote`, `/api/v1/endpoints/{id}/promote` | `identity_operation`, `change_record`, `audit_record` | Full `delta` not exposed; `delta_summary` counts. `reason` needs a column or comes from audit (OQ-1f). |
| `IdentityDecision` | `/api/v1/identity/decisions` | `identity_decision` | 90-day retention. |
| `IdentifierAmbiguity`, `BlocklistEntry`, `IdentityConstraint` | `/api/v1/identity/ambiguities*`, `/blocklist*`, `/constraints*` | `identifier_ambiguity`, `identifier_blocklist`, `identity_constraint` | Built-in blocklist rows are read-only. |
| `ChangeRecord` | `/api/v1/change-records`, `/api/v1/devices/{id}/history`, `/api/v1/endpoints/{id}/history` | `change_record` | 13-month retention. |
| CSV | `/api/v1/exports/{dataset}` | as the matching list | `audit_record` row per export. |
| `StreamEvent`, `Ev*` | `/api/v1/stream` | — (in-memory hub; `job_run`, `identity_*` sources) | |
| Idempotency | header on POSTs | new table (OQ-1d) | |

### 4.5 Operation inventory

| Tag | M | Operations |
|---|---|---|
| system | M1 | `getHealth`, `getReadiness`, `getSystemInfo` |
| setup | M1 | `getSetupStatus`, `completeSetup` |
| auth | M1 | `login`, `logout`, `getMe`, `updateMe`, `changeOwnPassword`, `stepUp`, `listOwnSessions`, `revokeOwnSession` |
| tokens | M1 | `listOwnTokens`, `createOwnToken`, `revokeOwnToken`, `listAllTokens`, `revokeAnyToken` |
| users | M1 | `listRoles`, `listUsers`, `createUser`, `getUser`, `updateUser`, `deleteUser`, `replaceUserRoles`, `resetUserPassword`, `listUserSessions`, `revokeUserSessions` |
| settings | M1 | `listSettings`, `getSetting`, `updateSetting` |
| audit | M1 | `listAuditRecords`, `getAuditRecord` |
| jobs | M1 | `listJobs`, `getJob`, `listJobRuns`, `getJobRun`, `cancelJobRun` |
| sites | M1 | `listSites`, `createSite`, `getSite`, `updateSite`, `deleteSite`, `listLocations`, `createLocation`, `getLocation`, `updateLocation`, `deleteLocation` |
| discovery | M2 | `getScopeAttestationStatement`, `listDiscoveryScopes`, `createDiscoveryScope`, `getDiscoveryScope`, `updateDiscoveryScope`, `deleteDiscoveryScope`, `listScopeRanges`, `addScopeRange`, `removeScopeRange`, `listDiscoveryJobs`, `startDiscoveryJob`, `getDiscoveryJob` |
| credentials | M2 | `listCredentialProfiles`, `createCredentialProfile`, `getCredentialProfile`, `updateCredentialProfile`, `deleteCredentialProfile`, `testCredentialProfile` |
| inventory | M2 | `listDevices`, `getDevice`, `updateDevice`, `deleteDevice`, `rediscoverDevice`, `listDeviceInterfaces`, `listDeviceComponents`, `listDeviceAddresses`, `listDeviceVlans`, `listInterfaces`, `getInterface`, `listInterfaceVlans`, `listIpAddresses`, `getIpAddress`, `listAddressAssignments`, `listVlans`, `getVlan`, `listVlanMembers` |
| sightings | M2 | `listFdbEntries`, `listArpEntries`, `listNeighbors` |
| endpoints | M2 | `listEndpoints`, `getEndpoint`, `updateEndpoint`, `listEndpointAttachments`, `listEndpointAddresses`, `locate` |
| topology | M2 | `getTopology`, `listTopologyLinks`, `getTopologyLink` |
| identity | M2 | `listIdentityCandidates`, `getIdentityCandidate`, `acceptIdentityCandidate`, `rejectIdentityCandidate`, `getDeviceIdentity`, `splitDevice`, `demoteDevice`, `promoteEndpoint`, `listIdentityOperations`, `getIdentityOperation`, `undoIdentityOperation`, `listIdentityDecisions`, `updateIdentifier`, `listIdentifierAmbiguities`, `clearIdentifierAmbiguity`, `listIdentifierBlocklist`, `addIdentifierBlocklistEntry`, `removeIdentifierBlocklistEntry`, `listIdentityConstraints`, `removeIdentityConstraint` |
| history | M2 | `listChangeRecords`, `listDeviceHistory`, `listEndpointHistory` |
| export | M2 | `exportDataset` |
| stream | M2 | `openEventStream` |

SPEC-002 §4.2 coverage: candidates list ✓ (D3 path change), accept ✓, reject ✓, device identity ✓, split ✓, undo ✓, promote ✓, demote ✓, identifier pin/ambiguity ✓, SSE identity events ✓; plus ambiguity clear, blocklist and constraints for the `identity.admin` actions listed in SPEC-002 §5.

### 4.6 Spectral ruleset (`api/.spectral.yaml`)

Extends `spectral:oas` recommended, plus:

| Rule | Checks | SEC |
|---|---|---|
| `onm-operation-permission` | `x-onm-permission` present and in the catalogue | SEC-010 |
| `onm-operation-step-up` | `x-onm-step-up` is a boolean | SEC-011 |
| `onm-operation-milestone` | `x-onm-milestone` ∈ {M1, M2} | — |
| `onm-public-has-empty-security` | public operations set `security: []` | SEC-001 |
| `onm-non-public-no-security-override` | no other operation overrides `security` | SEC-001 |
| `onm-get-no-step-up` | `GET` never requires step-up | SEC-005 |
| `onm-secret-fields-write-only` | `password`, `*_passphrase`, `community`, `private_key`, `secret`, `setup_token` properties are `writeOnly` | SEC-023 |
| `onm-token-field-write-only-or-once` | a `token` property is `writeOnly`, or `readOnly` + `x-onm-secret-once` | SEC-006, SEC-023 |
| `onm-paths-versioned` | paths are under `/api/v1` except `/health`, `/ready` | ADR-007 |
| `onm-operation-id-camel` | `operationId` is lowerCamelCase | codegen |
| `onm-error-responses-problem-json` | shared error responses use `application/problem+json` | ADR-007 |
| `onm-writes-csrf` | non-public `PUT`/`POST`/`PATCH`/`DELETE` reference the `X-ONM-Request` header | SEC-005 |

The permission list in the ruleset duplicates `x-onm-permission-catalogue`. Card API-01 adds a one-line CI check that the two lists are equal.

### 4.7 Database changes this API needs

None are made in this spec. They were added to SPEC-001 revision 3 on 2026-12-02 (OQ-1 resolved).

### 4.8 Reserved paths (M3+; not in the YAML)

| Milestone | Reserved prefix | For |
|---|---|---|
| M3 | `/api/v1/metrics` | `MetricStore` queries (series, rollups) |
| M3 | `/api/v1/events`, `/api/v1/syslog`, `/api/v1/traps` | Normalized events, raw syslog/trap views |
| M3 | `/api/v1/alerts`, `/api/v1/alert-rules`, `/api/v1/maintenance-windows` | Alerting |
| M3 | `/api/v1/notification-channels` | Email/Telegram/webhook channels (step-up, SEC-059/060) |
| M3 | `/api/v1/auth/mfa` | TOTP enrolment, recovery codes |
| M3–M4 | `/api/v1/reports` | PDF/CSV reports, SI hand-over |
| M4 | `/api/v1/plugins` | Plugin install/enable/config (step-up, SEC-049) |
| M4 | `/api/v1/config-snapshots`, `/api/v1/devices/{deviceId}/configs` | Config backup, diff, unredacted view (step-up, SEC-068) |
| M4 | `/api/v1/auth/oidc` | OIDC login |
| M5 | `/api/v1/collectors` | Remote collectors and enrolment |
| M5 | `/api/v1/backups` | Backup export/restore (step-up) |

These prefixes are also listed in `x-onm-reserved-paths`.

## 5. Security and safety

- **Authentication (SEC-001):** global security on every operation; five public operations (`/health`, `/ready`, `GET/POST /api/v1/setup`, `POST /api/v1/auth/login`), enforced by two lint rules and the `401` test.
- **Authorization (SEC-010, SEC-035, ADR-015 B):** permission per operation, catalogue embedded, default deny, role-matrix test. Operators run discovery on existing scopes only; scopes, credentials and users are admin-only; identity review is operator+admin; split/undo/demote/pin/ambiguity/blocklist are admin-only.
- **Step-up (SEC-011):** 16 operations flagged plus two server-enforced conditional cases (D19). Session-only.
- **Sessions and CSRF (SEC-004, SEC-005):** `__Host-` cookie with `HttpOnly; Secure; SameSite=Strict`; rotation on login and privilege change (`replaceUserRoles`); own-session and admin session revocation; `X-ONM-Request` + `Origin` check.
- **Tokens (SEC-006):** `onm_` prefix, shown once, mandatory expiry ≤ 365 days, scopes ⊆ owner's permissions, last-used time and IP, admin list/revoke.
- **First run (SEC-007):** setup token from the console; `410` afterwards.
- **Validation and limits (SEC-018, SEC-019):** strict request schemas, length limits on strings, 1 MiB body limit, bounded `limit`, bounded arrays, rate limits with `429`, SSE connection cap.
- **Secrets (SEC-023, SEC-024):** write-only inputs; metadata-only reads; no secret fingerprints; job params and SSE events reference credential profile ids only.
- **Collection scope (SEC-026, SEC-030–034):** attestation flow (D24), range limits and deny-list errors, operator cannot widen a scope, `test` and `rediscover` pass the dispatch scope check.
- **Identity (SEC-039):** `identity.strong_id_changed` event; merges never automatic between first-party devices (ADR-015 C) — the API only applies merges an operator accepted.
- **Exports (SEC-051, SEC-057, SEC-062):** `export` permission, audit, metadata header, formula neutralization, row cap.
- **Audit (SEC-040):** every state-changing operation that SEC-040 lists declares `x-onm-audit`; the audit API is read-only (SEC-041).
- **Untrusted text (SEC-020):** flagged in descriptions.
- **Read-only towards devices:** no device write exists; `PATCH` only edits ONM data.

## 6. Non-functional requirements

- **Latency:** list endpoints p95 ≤ 300 ms at tier S (PRD §6). Every list filter and sort key maps to an index in SPEC-001 (for example `ix_device__name_trgm`, `ix_fdb_entry__mac`, `ix_identity_candidate__queue`). Default page 50, max 200.
- **Topology:** a tier-M graph (1,000 devices, ~5,000 links) in ≤ 1 s server time; `ETag`/`If-None-Match` avoids re-sending an unchanged graph.
- **Export:** 50,000 interface rows streamed in ≤ 10 s; memory bounded by streaming.
- **SSE:** ≤ 5 streams per user; hub memory bounded by the 10,000-event ring.
- **Observability:** per-operation metrics labelled by `operationId` (`onm_http_requests_total`, `onm_http_request_duration_seconds`), structured logs with the correlation id, `onm_sse_clients` gauge.
- **Localization:** problem `title` is English; the UI localizes by `code`. Attestation statements come in `en` and `vi`.

## 7. Acceptance criteria

Spec deliverable (this PR):
- [x] `api/openapi.yaml` is a valid OpenAPI 3.1.0 document (Redocly CLI `lint`, recommended rules: no errors, no warnings; `@apidevtools/swagger-parser` `validate`: OK).
- [x] Spectral with `api/.spectral.yaml` reports no findings at severity warn or above.
- [x] Every operation declares `x-onm-permission` from the catalogue, `x-onm-step-up` and `x-onm-milestone` (enforced by the ruleset; a deliberately broken copy had every injected fault reported, §8).
- [x] No response schema contains a readable secret; secret inputs are `writeOnly` (ruleset).
- [x] All M1 and M2 resources in §2 are present (§4.5), including every SPEC-002 §4.2 endpoint.
- [x] The TypeScript client generates (`openapi-typescript`) and type-checks (`tsc --strict --noEmit`).
- [ ] Go server stubs generate with the pipeline chosen in API-01 (not run here: no Go toolchain in this session; risk R1).
- [ ] Prism mock serves the document (not run here).

Implementation (checked in the cards, §9):
- [ ] Server refuses to start if any registered route lacks a permission; the router and the spec list the same operations.
- [ ] `401` test over every non-public operation passes (SEC-001).
- [ ] Role-matrix test over every operation × {viewer, operator, admin, admin without step-up, narrow token} passes (SEC-010, SEC-011).
- [ ] Secret canary test over every operation's responses passes (SEC-023).
- [ ] Response validation against the spec is on in integration tests and passes.
- [ ] Drift check and `oasdiff breaking` run in CI.
- [ ] Merged-device redirect: `GET /devices/{merged}` → `307` to the survivor; `PATCH` → `409 device-merged` (fixture S13 merge).
- [ ] SSE: a viewer does not receive `identity.*`-restricted events it lacks permission for; replay with `Last-Event-ID` works inside the window and yields `stream.resync` outside it.

## 8. Test plan

**Validation run for this spec (2026-12-02, Windows 10, Node 24.18.0, tools installed with npm in a scratch directory outside the repo):**

| Command | Result |
|---|---|
| `npx redocly lint api/openapi.yaml` (`@redocly/cli` 1.34.3, built-in `recommended`) | "Your API description is valid", 0 errors, 0 warnings |
| `npx spectral lint api/openapi.yaml --ruleset api/.spectral.yaml --fail-severity=warn` (`@stoplight/spectral-cli` 6.14.2) | "No results with a severity of 'warn' or higher found!", exit 0 |
| Same Spectral command on a scratch copy with injected faults: a missing permission, an unknown permission, step-up on a `GET`, a `security` override on a non-public operation, a non-write-only `community`, a plain `token` property, two writes without the CSRF header, a path outside `/api/v1`, and duplicated operations | 11 errors; every injected fault reported (the duplicated operations produced two `operationId` errors) |
| `SwaggerParser.validate('api/openapi.yaml')` (`@apidevtools/swagger-parser` 10.1.1) | OK, OpenAPI 3.1.0, 95 paths |
| `npx openapi-typescript api/openapi.yaml -o schema.d.ts` (7.4.4) then `npx tsc --noEmit --strict schema.d.ts` (TypeScript 5.6.3) | generated 9,141 lines; `tsc` OK |
| Go codegen (`oapi-codegen`) | **Not run** (no Go toolchain on this machine) |
| Prism mock | **Not run** |

**Tests the cards add:** contract (permission map completeness, role matrix, 401, canary, response validation), unit (cursor encode/decode, ETag, idempotency store, problem writer, CSRF), integration against PostgreSQL (lists with each filter and sort, merged redirect, undo-blocked, scope limits and attestation, credential test scope check), SSE (permission filtering, replay, resync, cap), E2E (UI login → setup → scope → discovery → device list) against the SNMP simulator.

## 9. Work breakdown (proposed task cards, API side)

Handlers live in `internal/api/handlers/<group>/` and call module services; they never touch another module's tables (SPEC-001 §3.1). SPEC-002 card ID-07 proposed `api/handlers/identity/**`; this spec moves Go code out of `api/` so that `api/` holds only the contract.

### M1

| Card | Summary | Gate | Owns paths | Depends on |
|---|---|---|---|---|
| CARD-M1-API-01 | API toolchain: Spectral + Redocly in CI, catalogue/ruleset equality check, Go codegen spike (oapi-codegen, down-convert fallback), TS codegen, drift check, `oasdiff breaking`, Prism mock target | G0 (permissive dev tools) | `api/redocly.yaml`, `tools/apigen/`, `internal/api/gen/`, `web/src/api/gen/`, `.github/workflows/api.yml`, `Makefile` (api targets) | SPEC-005 merged |
| CARD-M1-API-02 | HTTP platform: correlation id, problem writer + catalogue, request validation, body limit, security headers, CSRF check, rate limiter, cursor codec, ETag/If-Match helpers, idempotency store + migration | G1 (security, migration) | `internal/api/httpx/`, one idempotency migration (number allocated by the Planner, SPEC-001 §4.18) | API-01, DB-01 |
| CARD-M1-API-03 | AuthN/AuthZ middleware: cookie sessions, bearer tokens, permission map from the embedded spec (fail closed), token scope narrowing, step-up check; permission-completeness, 401 and role-matrix test harness | G1 (auth/RBAC) | `internal/authz/`, `internal/api/authn/`, `test/contract/authz/` | API-02, DB-04 |
| CARD-M1-API-04 | System, setup, auth endpoints (login, logout, me, step-up, password, own sessions) | G1 (auth) | `internal/api/handlers/system/`, `.../setup/`, `.../auth/` | API-03 |
| CARD-M1-API-05 | Users, roles, own and admin API tokens | G1 (auth) | `internal/api/handlers/users/`, `.../tokens/` | API-03 |
| CARD-M1-API-06 | Settings and audit read | G0 | `internal/api/handlers/settings/`, `.../audit/` | API-03, DB-05 |
| CARD-M1-API-07 | Jobs and job runs (read, cancel); sites and locations | G0 | `internal/api/handlers/jobs/`, `.../sites/` | API-03, DB-03, DB-07 |
| CARD-M1-API-08 | UI API client wrapper (CSRF header, idempotency keys, problem parsing, cursor iterator, step-up retry) + mock fixtures | G0 | `web/src/api/client/`, `web/src/api/mocks/` | API-01 |
| CARD-M1-API-09 | Secret canary contract test over all operations | G0 | `test/contract/secrets/` | API-04, API-05 |

### M2

| Card | Summary | Gate | Owns paths | Depends on |
|---|---|---|---|---|
| CARD-M2-API-10 | Discovery scopes, ranges, attestation, discovery runs | G1 (collection scope) | `internal/api/handlers/discovery/` | API-03, DB-10 |
| CARD-M2-API-11 | Credential profiles (write-only secrets, metadata reads, test through the scope-checked dispatcher) | G1 (credentials) | `internal/api/handlers/credentials/` | API-03, DB-10, DB-06 |
| CARD-M2-API-12 | Devices, interfaces, components, addresses, VLANs, sightings; device edit/delete/rediscover; merged-device redirect middleware | G0 | `internal/api/handlers/inventory/`, `internal/api/handlers/sightings/` | API-03, DB-11, DB-14 |
| CARD-M2-API-13 | Endpoints, attachments, locate | G0 | `internal/api/handlers/endpoints/` | API-12, DB-15 |
| CARD-M2-API-14 | Topology graph and links | G0 | `internal/api/handlers/topology/` | API-12, DB-16 |
| CARD-M2-API-15 | Identity endpoints (API part of SPEC-002 ID-07) | G1 (RBAC rules) | `internal/api/handlers/identity/` | API-12, ID-06 |
| CARD-M2-API-16 | Change history and CSV export (SEC-057, SEC-062) | G0 | `internal/api/handlers/history/`, `internal/api/handlers/export/` | API-12, API-13, API-14 |
| CARD-M2-API-17 | SSE hub: `/stream`, publisher interface, permission filtering, replay ring, resync, caps | G1 (SEC-019) | `internal/stream/`, `internal/api/handlers/stream/` | API-03 |

Parallelism: after API-01…03, cards 04–08 touch disjoint paths and can run in parallel. In M2, API-10, 11, 12 and 17 can start together; 13 and 14 after 12; 15 after 12 and ID-06; 16 last.

## 10. Risks and open questions

### Risks
| ID | Risk | Mitigation |
|---|---|---|
| R1 | Go generators have incomplete OpenAPI 3.1 support. | API-01 spike first; fallback = down-convert to 3.0.3 in the build; the spec avoids 3.1 features the converter cannot map. Escalate to the owner if neither works (the alternative is to author in 3.0.3, which would need an ADR-007 amendment). |
| R2 | A 9k-line single file is hard to review. | Generated docs (Redocly) in CI artifacts; split into referenced files later if review hurts. |
| R3 | The UI needs total counts that cursor pagination does not give. | Badge counts come from SSE (`open_count`) and small dedicated fields; add `count` endpoints later without a breaking change. |
| R4 | Topology graph size beyond tier M. | `truncated` flag and neighbourhood queries (`device_id`, `depth`). |
| R5 | `307` for merged devices surprises automation clients that do not follow redirects. | Documented; `resolve_merged=false` gives the alias explicitly. |

### Open questions for the owner (recommendation in bold)

| ID | Question | Recommendation |
|---|---|---|
| OQ-1 | SPEC-001 lacks columns this API needs: (a) `user_session.step_up_at` (SEC-011); (b) `api_token.last_used_ip` (SEC-006); (c) `job_run.cancel_requested_at` (SEC-033 cancel within 5 s); (d) an `api_idempotency` table `(principal_key, key, request_hash, status, response jsonb, created_at, expires_at)` (D13); (e) `discovery_scope.allow_snmp_v2c boolean`, `public_ranges_acknowledged boolean`, `attestation_version text` (SEC-027, SEC-031, SEC-034); (f) `identity_operation.reason text` (or read it from the audit record). | **Add all six in a small SPEC-001 revision before DB-04/07/10/13 start.** I did not edit SPEC-001 (file ownership). |
| OQ-2 | API version naming: contract `info.version` 0.x until the first release, then 1.x; `/api/v1` stays until a post-release break. | **Accept** (§3.6). |
| OQ-3 | Before the first release, may breaking changes stay inside `/api/v1` with G1 approval? | **Yes**: there are no external clients yet. |
| OQ-4 | `settings.read` for operators (not viewers). | **Accept.** Settings hold no secrets but are operational detail. |
| OQ-5 | How viewers get `export` (ADR-015 F "assignable to viewers") when roles are fixed. | **A boolean setting `auth.viewer_export` (default false).** Alternative: per-user permission grants (needs a `user_permission` table). |
| OQ-6 | SPEC-002 "Defer" review action has no stored state. | **UI-only "skip for now" in v1**; add a `deferred_until` column later if needed. |
| OQ-7 | Step-up operations cannot be done with API tokens (`403 step-up-not-available`). This blocks automating user, scope and credential management. | **Accept for v1.** Revisit with a dedicated, short-lived "admin automation" token type if SIs ask. |
| OQ-8 | Path style differs from SPEC-002 §4.2: `/accept` instead of `:accept`, and `/identity/candidates?site_id=` instead of `/sites/{siteId}/identity/candidates`. | **Accept** (D3, D4). SPEC-002 called its paths proposals. |
| OQ-9 | Merged device reads: `307` redirect by default (with `resolve_merged=false`), writes `409`. | **Accept** (D20). Alternative: always `200` with the alias body and let the UI navigate. |
| OQ-10 | Viewers can read endpoints (MACs, hostnames, IPs), which are personal-ish data (SEC-051, RR-08). | **Keep viewer read** (P4 persona needs "where is it plugged in"); exports still need `export`. Alternative: a separate `endpoints.read` for operator+ only. |
| OQ-11 | Credential test is synchronous (≤ 15 s), not a job. | **Accept.** |
| OQ-12 | Problem type URIs: `urn:onm:problem:<code>` vs `https://<project site>/problems/<code>`. | **URN** (no promise of a hosted page). |
| OQ-13 | Permission names (§3.3), including the split `inventory.edit` / `inventory.delete` and `identity.admin` (from SPEC-002 §5). | **Accept the catalogue.** It becomes the code catalogue and the `role.permissions` seed. |
| OQ-14 | Single-site guard: `POST /sites` refuses a second active site until M5. | **Accept.** |
| OQ-15 | Export metadata goes in a response header and the filename, not in a CSV comment row. | **Accept**; the SI hand-over report (M3–M4) carries visible metadata. |
| OQ-16 | `identity.strong_id_changed` in M2 is SSE + audit only, because the `event` table arrives in M3. | **Accept**; M3 backfills nothing, it just starts storing events. |

### Assumptions
- A-1: v1 runs one `onm-server` process, so the SSE hub and the rate limiter are in memory.
- A-2: The UI and API are served from the same origin, so no CORS is configured (cross-origin requests are rejected).
- A-3: Go 1.22+ `net/http` routing patterns are acceptable for the server (ADR-002); no third-party router is required.
