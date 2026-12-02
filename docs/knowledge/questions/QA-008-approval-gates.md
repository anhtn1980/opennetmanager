# QA-008 — Which agent work needs engineer approval?

- **Status:** Accepted
- **Date:** 2026-12-02
- **Related decisions:** ADR-014

## Answer
G0 (automatic, CI + reviewer agent): implementation inside an approved spec, tests, docs, refactors and bug fixes that change no contract.
G1 (engineer): ADRs, API, plugin-protocol or DB-schema changes, security/credential code, risky dependencies, collection scope or rate limits, anything near device writes.
G2 (owner only): releases, license, enabling write capabilities, making the repository public.
Full matrix: `docs/development/AGENT_WORKFLOW.md` §3.
