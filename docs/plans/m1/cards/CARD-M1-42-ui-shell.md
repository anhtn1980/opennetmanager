# CARD-M1-42: UI shell: routing, layout, i18n (EN/VI), auth guard

- **Spec:** ADR-006; PRD §6 (localization); M1 scope
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-42-ui-shell`
- **Depends on:** [CARD-M1-41](CARD-M1-41-ui-client.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 3
- **Labels:** `gate:G0` `milestone:M1` `wave:3` `area:web` `size:M`

## Goal
The application frame: routes, layout, navigation, theme, i18n with English and Vietnamese, and the guard that redirects unauthenticated users.

## Owned paths (may modify only these)
- `web/src/app/`
- `web/src/i18n/`
- `web/src/components/`
- `web/src/routes/`
- `web/public/`
- `docs/change-management/unreleased/CARD-M1-42.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- ADR-006
- PRD §6 (EN/VI from M1, no hard-coded strings)
- SPEC-005 §3.8
- SPEC-004 SEC-020, SEC-021

## Acceptance criteria
- [ ] React Router layout with sidebar/top bar, empty route slots for the M2 areas (disabled "coming in M2" entries are not required), error boundary, 404 page, theme tokens; no external fonts or scripts (SEC-021).
- [ ] i18n with i18next: `en` and `vi` catalogues in `web/src/i18n/locales/`; a Vitest test fails when a key exists in one catalogue and not the other, and the `no-literal-string` lint rule (CARD-M1-08) passes for all components; language switch persisted per user (`updateMe.locale`) with fallback to the browser language.
- [ ] Auth guard: the shell asks `getMe`/`getSetupStatus` and routes to `/setup`, `/login` or the app; the 401 handler clears state and redirects. Route and component stubs for `/login` and `/setup` are placeholders that CARD-M1-43 replaces by owning `web/src/features/auth/`.
- [ ] A shared `<UntrustedText>` component renders device/network strings as text only (SEC-020) with a unit test using `<script>` and ANSI payloads.
- [ ] `npm run typecheck && npm run lint && npm test && npm run build` pass; Vietnamese strings reviewed for diacritics.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-42.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-020
- SEC-021

## Out of scope
- Login and setup screens (CARD-M1-43).
- Empty inventory page (CARD-M1-44).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#73](https://github.com/anhtn1980/opennetmanager/pull/73) finding 6: the URL allow-list of the build check lives in `web/scripts/` (owned by CARD-M1-08). `new URL(p, "http://localhost")` is rejected, and the Reviewer expects `react-router` to contain such a URL (not verified). The Planner decides who may extend the list.
- [#73](https://github.com/anhtn1980/opennetmanager/pull/73) findings 3 and 10: `check-dist.mjs` still misses backslash URL forms, newlines inside a scheme, CSS and JavaScript escapes, `const e=eval`, `Function(a,b)`, string `setTimeout`, anything under `https://react.dev/errors/`, scripts or handlers hidden by unusual comment, `title`, `textarea` or end-tag markup, and `javascript:` in a meta refresh. The CSP is the runtime control. The files belong to CARD-M1-08, so a fix needs a Planner assignment.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
