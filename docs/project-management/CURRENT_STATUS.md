# Current Status

**As of:** 2026-12-02
**Phase:** M0.5 — Design hardening (M0 complete)
**Work mode:** Specs in progress; no implementation yet
**Repository:** `anhtn1980/opennetmanager`

## Completed
- M0 documentation foundation (39 files).
- Design review 2026-12: [DESIGN_REVIEW_2026-12.md](../architecture/DESIGN_REVIEW_2026-12.md).
- PRD v0.1 with personas, scale tiers, cadence/retention and NFRs: [PRODUCT_REQUIREMENTS.md](../product/PRODUCT_REQUIREMENTS.md).
- ADR-001…014 written; scope, stack, license and config-backup decisions accepted by the owner on 2026-12-02.
- Agent delivery workflow with approval gates and templates: [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md).
- Roadmap v2 (M0.5 → M6).

## Accepted decisions (2026-12-02)
Target SMB/office, integrators and distributors, one site first (tier S ≤ 300 devices). Go modular monolith, PostgreSQL, Postgres job queue, out-of-process gRPC plugins, React + TS UI, local auth + RBAC, Docker Compose, Apache-2.0, read-only config backup in M4.

## Awaiting owner confirmation (G1)
ADR-007 (contract-first API), ADR-012 (remote collectors), ADR-013 (identity reconciliation), ADR-014 (gate matrix).

## Not yet implemented
Everything at runtime: no application code, CI, tests, database, plugins or UI exist yet.

## Current instruction
Complete the M0.5 specs (data model v2, identity reconciliation, plugin protocol, threat model, OpenAPI v0) and get G1 approval before any M1 code.
