# Decision Log

| ID | Decision | Status | Record |
|---|---|---|---|
| D-001 | Local-first hybrid deployment | Accepted | QA-001 |
| D-002 | Plugin-first, vendor-neutral core | Accepted | QA-002 |
| D-003 | Read-only toward managed devices until M6 | Accepted | QA-003 |
| D-004 | GitHub is the project source of truth for multi-agent work | Accepted | QA-007 |
| D-005 | License: Apache-2.0 (owner delegated) | Accepted | [ADR-010](adr/ADR-010-license-apache-2.md) |
| D-006 | Runtime Go modular monolith; database PostgreSQL | Accepted | [ADR-002](adr/ADR-002-core-runtime-go.md), [ADR-003](adr/ADR-003-database-postgresql.md) |
| D-007 | Target: SMB/office, integrators, distributors; one site first; tier S ≤ 300 devices | Accepted | [ADR-001](adr/ADR-001-target-market-and-scale.md) |
| D-008 | Job queue on PostgreSQL | Accepted | [ADR-004](adr/ADR-004-job-queue-on-postgres.md) |
| D-009 | Out-of-process plugins over gRPC, Go/Python SDKs | Accepted | [ADR-005](adr/ADR-005-plugin-out-of-process-grpc.md) |
| D-010 | UI: React + TypeScript + Vite | Accepted | [ADR-006](adr/ADR-006-ui-react-typescript.md) |
| D-011 | Contract-first OpenAPI 3.1, REST + SSE | Accepted | [ADR-007](adr/ADR-007-api-contract-first.md) |
| D-012 | Local auth + RBAC + encrypted credential vault; OIDC optional | Accepted | [ADR-008](adr/ADR-008-auth-rbac.md) |
| D-013 | Deployment: Docker Compose, single site (+ `onm-plugins` from M4) | Accepted | [ADR-009](adr/ADR-009-deployment-docker-compose.md) |
| D-014 | Read-only config backup in scope (M4) (owner delegated) | Accepted | [ADR-011](adr/ADR-011-config-backup-read-only.md) |
| D-015 | Multi-site through outbound remote collectors | Accepted | [ADR-012](adr/ADR-012-multi-site-remote-collectors.md) |
| D-016 | Device identity reconciliation approach | Accepted | [ADR-013](adr/ADR-013-device-identity-reconciliation.md) |
| D-017 | Agent delivery workflow and approval gates | Accepted | [ADR-014](adr/ADR-014-agent-delivery-workflow.md) |
| D-018 | M0.5 spec decisions: SPEC-001…004 approved; plugin container (M4), identity roles, no auto-merge, rollups, master key file-only, other recommendations | Accepted | [ADR-015](adr/ADR-015-m0-5-spec-decisions.md) |
| D-019 | SPEC-005 OpenAPI v0 approved; OQ-1…16 accepted (step-up not available to API tokens, `auth.viewer_export`, single-site guard) | Accepted | [ADR-016](adr/ADR-016-spec-005-decisions.md) |
| D-020 | M1 plan approved (50 cards, 9 waves); OQ-M1-01…18 accepted as recommended | Accepted | [ADR-017](adr/ADR-017-m1-implementation-decisions.md) |
| D-021 | `onm_maint` manages partitions by owning the partitioned parents (option A); no default `DELETE` | Accepted | [ADR-018](adr/ADR-018-maintenance-role-partitions.md) |
| D-022 | G1 development dependencies for the web project (`@eslint/js`, `typescript-eslint`, `eslint-plugin-i18next`, `@types/react`, `@types/react-dom`, `@types/node`) and `license-checker` 25.0.1 (owner, 2026-12-03) | Accepted | [ADR-019](adr/ADR-019-m1-wave2-approvals.md) |
| D-023 | Supply-chain gate: unrated Go advisories fail unless excepted; BlueOak-1.0.0 excepted for `minimatch` 11.0.10 and `@isaacs/nonrecursive-glob-match` 1.1.0 only; `faker` GHSA-qxc2-j82w-r537 excepted until 2027-03-02; dependency upgrades in a separate PR #79 (owner, 2026-12-03) | Accepted | [ADR-019](adr/ADR-019-m1-wave2-approvals.md) |
| D-024 | PR #75 spec-silent choices and size; PR #76 problem titles, unstated behaviour and size; G1 merges of #73, #75, #76, #77 (owner, 2026-12-03 and 2026-12-04) | Accepted | [ADR-019](adr/ADR-019-m1-wave2-approvals.md) |
| D-025 | One secret-scan allow entry for a placeholder token in `internal/api/httpx/validate_test.go`, rule `generic-api-key` only (owner, 2026-12-04) | Accepted | [ADR-019](adr/ADR-019-m1-wave2-approvals.md) |
| D-026 | Standing delegation to the coordinating session, autonomy level B, limits in AGENT_WORKFLOW §3.1 (owner, 2026-12-04) | Accepted | [ADR-020](adr/ADR-020-delegated-approval.md) |
| D-027 | PR #82: migration `0002` and the Reviewer's recommendations on its spec-silent choices, including size and keeping `DELETE` for `onm_app` in M1 (owner, 2026-12-04) | Accepted | [ADR-021](adr/ADR-021-m1-batch3-approvals.md) |
| D-028 | PR #86: password hashing and policy choices; in-repo common-password list now, public corpus decided before CARD-M1-50; concurrency cap to be added to CARD-M1-25 or 30. Unicode normalisation not decided (owner, 2026-12-04) | Accepted | [ADR-021](adr/ADR-021-m1-batch3-approvals.md) |
| D-029 | PR #83: UI client session, CSRF and step-up choices; merge approved again after the abort fix (owner, 2026-12-04) | Accepted | [ADR-021](adr/ADR-021-m1-batch3-approvals.md) |
| D-030 | PR #84: `onm_app` may not `UPDATE` or `DELETE` `change_record`; no foreign key on `site_id`; merge after #82 (owner, 2026-12-04) | Accepted | [ADR-021](adr/ADR-021-m1-batch3-approvals.md) |
| D-031 | PR #85 (G0) merged by the coordinating session under AGENT_WORKFLOW §3.1 item 2, without asking the owner (2026-12-04) | Accepted | [ADR-021](adr/ADR-021-m1-batch3-approvals.md) |
| D-032 | Standing delegation for all G1 pull requests with exact-head CI and independent review; G2 remains manual | Accepted | [ADR-023](adr/ADR-023-all-g1-delegation.md) |
| D-033 | Precedence between configuration and stored settings for session timeouts and update checks; implemented in #105. The ADR status is still Proposed and needs the owner's confirmation | Proposed | [ADR-022](adr/ADR-022-m1-settings-precedence.md) |

Material decisions require an ADR in `adr/` documenting context, options, decision, consequences and status.
