# Backlog

Detailed scope per milestone is in [ROADMAP.md](ROADMAP.md). Items become task cards (GitHub issues) only after the milestone's specs pass their gate.

## M0 — Foundation
- [x] Project charter and architecture principles.
- [x] Logical data model and API draft.
- [x] Plugin-first integration principles.
- [x] Agent onboarding and handover rules.

## M0.5 — Design hardening
- [x] Design review, PRD and ADR-001…014 (DESIGN_REVIEW_2026-12).
- [x] License selected: Apache-2.0 (ADR-010).
- [x] Runtime, database, queue, UI, auth and deployment ADRs accepted.
- [x] Owner confirmed ADR-007, ADR-012, ADR-013 and ADR-014 (2026-12-02).
- [x] Data model v2 spec (SPEC-001).
- [x] Identity reconciliation spec + golden fixtures (SPEC-002).
- [x] Plugin protocol v0 (SPEC-003).
- [x] Threat model (SPEC-004).
- [x] OpenAPI v0 (SPEC-005).
- [x] Add `LICENSE` and `NOTICE` files.
- [ ] Create M1 task cards.

## M1 — Walking skeleton
- [ ] Monorepo layout and module-boundary lint.
- [ ] CI: lint, tests, license scan, multi-arch image.
- [ ] Config, logging, `/health`, `/metrics`.
- [ ] PostgreSQL migrations framework.
- [ ] Auth, RBAC, audit, credential vault.
- [ ] OpenAPI server stubs + generated TS client.
- [ ] UI shell (login, i18n EN/VI).
- [ ] Docker Compose + install guide.
- [ ] SNMP simulator fixtures (tier S) in CI.

## M2 – M6
See ROADMAP.md; break into cards when M1 is near completion.
