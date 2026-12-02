# ADR-017: M1 implementation decisions

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
The M1 plan ([M1_PLAN.md](../../plans/m1/M1_PLAN.md), 50 task cards, merged in PR #9) listed open questions OQ-M1-01…18, each with a recommended default.

## Decision
The owner accepted all recommended defaults. Lasting consequences:
- **OQ-M1-01** M1 shows a client-side empty inventory state; `listDevices` and the `device` table stay in M2.
- **OQ-M1-02** `/metrics` is served only on a separate management listener (`:9100`), never published by Compose.
- **OQ-M1-03** Responses of `x-onm-secret-once` operations are not stored in `api_idempotency`.
- **OQ-M1-04** The API rate limiter and `429` path move to M2 (login throttling stays in M1).
- **OQ-M1-05** In-house migration runner (no `goose`).
- **OQ-M1-07** Migration-only G1 cards 13, 23 and 24 are reviewed as one batch against SPEC-001.
- **OQ-M1-08** Compose init script sets DB role logins from Docker secrets; out-of-order migrations are an error in production and allowed with `ONM_ENV=dev|test`.
- **OQ-M1-09** `vault_entry.purpose` gains the value `system_canary` (SPEC-001 CHECK change, applied in CARD-M1-15 / migration 0005).
- **OQ-M1-10** Session bounds: idle 5–120 min (default 30), absolute 1–24 h (default 12).
- **OQ-M1-11** `auth_identity` is created in migration 0003.
- **OQ-M1-12** Module path `github.com/anhtn1980/opennetmanager`; Go is the current stable 1.x (at least 1.22).
- **OQ-M1-13** `buf` and an SNMP-only simulator subset are pulled into M1.
- **OQ-M1-14** `golangci-lint` (GPL-3.0) is approved as a CI-only tool, not linked or shipped; the dependency allow-list in M1_PLAN §14 is pre-approved for M1.
- **OQ-M1-15** Admin UI screens for users, tokens, sessions, audit and settings move to M2; M1 exposes them through the API.
- **OQ-M1-16** M1 maintenance runs as an in-process ticker with advisory locks.
- **OQ-M1-17** Cards write changelog fragments in `docs/change-management/unreleased/`; the Reporter folds them into the changelog and status files.
- **OQ-M1-18** Run 4–6 implementer agents at a time in the wave order.

## Consequences
Implementation can start with wave 0 (CARD-M1-01). CARD-M1-15 must also update SPEC-001 §4 for `system_canary`. Dependencies outside the §14 allow-list need a G1 approval.

## Follow-up actions
Owner: enable GitHub private vulnerability reporting; after CARD-M1-02 merges, configure branch protection with the required checks listed in `docs/development/CI.md`.
