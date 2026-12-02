# Changelog

## 2026-12-02 — M1 plan approved
- Merged the M1 plan (`docs/plans/m1/`: 50 task cards, 9 waves, ownership map) (PR #9). Created 28 labels and issues #10–#59 (CARD-M1-01…50).
- Added ADR-017 (OQ-M1-01…18 accepted as recommended).

## 2026-12-02 — M0.5 complete
- Merged SPEC-005 (OpenAPI v0: `api/openapi.yaml`, `api/.spectral.yaml`) (PR #7). Added ADR-016 (SPEC-005 decisions).
- SPEC-001 revision 3: `user_session.step_up_at`, `api_token.last_used_ip`, `job_run.cancel_requested_at`, `discovery_scope.allow_snmp_v2c`/`public_ranges_acknowledged`/`attestation_version`, `identity_operation.reason` and the `api_idempotency` table.
- Updated roadmap, backlog, decision log, status, next actions and handover.

## 2026-12-02 — M0.5 specs approved
- Merged SPEC-001 (data model v2), SPEC-002 (identity reconciliation + fixtures), SPEC-003 (plugin protocol v0: proto + JSON schemas) and SPEC-004 (threat model, SEC-001…090) after cross-review and G1 approval (PRs #2–#5).
- Added ADR-015 (owner decisions A–F); amended ADR-004, ADR-005, ADR-008 and ADR-009; updated PRD §4 retention.
- Added `docs/specs/README.md`; marked `DATABASE_SCHEMA.md` as superseded by SPEC-001.
- Updated roadmap, backlog, decision log, status, next actions and handover.

## 2026-12-02 — Design review and M0.5 plan
- Added design review (`docs/architecture/DESIGN_REVIEW_2026-12.md`) and PRD v0.1 (`docs/product/PRODUCT_REQUIREMENTS.md`).
- Added ADR-001…014 in `docs/change-management/adr/`; accepted target market/scale, Go, PostgreSQL, Postgres job queue, gRPC plugins, React UI, auth/RBAC, Docker Compose, Apache-2.0 and read-only config backup.
- Added agent delivery workflow with approval gates and spec, task-card and report templates.
- Rewrote roadmap (v2, M0.5–M6), backlog, decision log, current status, next actions and handover; deprecated SESSION_SUMMARY.md.
- Accepted ADR-007, ADR-012, ADR-013 and ADR-014; added Apache-2.0 `LICENSE`, `NOTICE` and `.gitattributes`.

## 2026-12-02
- Added project handover checkpoint for owner research and next-session architecture review.
- Marked M0 documentation as complete and M1 implementation as not started.
- Recorded an explicit pause: review scope, architecture and technology choices before creating implementation work.

## Unreleased
- Established OpenNetManager M0 documentation foundation.
- Added agent operating guide, project charter, architecture drafts, logical data model, API draft, plugin/deployment/security principles.
- Added project management, knowledge base, Q&A, development standards and handover templates.

This changelog records repository changes; it does not imply runtime features are implemented.
