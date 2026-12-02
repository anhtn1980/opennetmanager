# Agent Operating Guide

This repository is the source of truth for OpenNetManager. Do not rely on chat history when a decision or status can be recorded here.

## Mandatory onboarding
Before work:
1. Read `README.md` and this file.
2. Read `docs/project-management/PROJECT_CHARTER.md`.
3. Read architecture documents relevant to the task.
4. Read `docs/change-management/DECISION_LOG.md`.
5. Read `docs/project-management/CURRENT_STATUS.md` and `NEXT_ACTIONS.md`.
6. Read relevant backlog items and existing handovers.

## Working rules
- One clearly identified owner per task; use a dedicated branch for non-trivial changes.
- Keep the core vendor-neutral. Put vendor-specific behavior in adapters/plugins.
- M0 is read-only. Do not implement device configuration writes in M0.
- Never commit credentials, tokens, customer network diagrams, or sensitive device inventories.
- Do not claim a feature is implemented without code and test evidence.
- Record assumptions and unresolved questions explicitly.
- Prefer small, reviewable changes with tests and documentation.

## End-of-task handover
Update, as applicable:
- `docs/project-management/CURRENT_STATUS.md`
- `docs/project-management/NEXT_ACTIONS.md`
- `docs/change-management/CHANGELOG.md`
- `docs/change-management/DECISION_LOG.md` and an ADR for material decisions
- `docs/knowledge/QA_INDEX.md` and a QA entry for durable answers
- `docs/handover/HANDOVER.md`

Include changed files, commands run, test results, known limitations, and the exact next action. Never report tests as passing if they were not run.
