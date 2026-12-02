# CARD-M1-08: Web scaffold: Vite + React + TypeScript, lint rules, CI, Go embed

- **Spec:** ADR-006; SPEC-004 SEC-020, SEC-021
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-08-web-scaffold`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:web` `size:M`

## Goal
Create the `web/` project so UI cards can start: build, type check, lint (including the untrusted-text rule), unit tests, CI and the Go embed of the built assets.

## Owned paths (may modify only these)
- `web/package.json`
- `web/package-lock.json`
- `web/tsconfig.json`
- `web/vite.config.ts`
- `web/index.html`
- `web/eslint.config.js`
- `web/vitest.config.ts`
- `web/src/main.tsx`
- `web/src/vite-env.d.ts`
- `web/embed.go`
- `web/dist/.gitkeep`
- `web/scripts/`
- `.github/workflows/ci-web.yml`
- `make/web.mk`
- `docs/change-management/unreleased/CARD-M1-08.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- ADR-006
- SPEC-004 SEC-020, SEC-021
- SPEC-005 §3.8 client rules 7
- docs/development/CODING_STANDARDS.md

## Acceptance criteria
- [ ] Vite + React 18/19 + TypeScript `strict`; `npm ci && npm run build` produces `web/dist`; `npm run typecheck`, `npm run lint`, `npm test` (Vitest) pass. Package manager and lockfile committed (SEC-080).
- [ ] ESLint forbids `dangerouslySetInnerHTML`, `innerHTML`/`outerHTML` assignment, `eval`/`new Function` and `i18next/no-literal-string` in components (SEC-020); a lint fixture proves each rule fires.
- [ ] Build check script fails if `dist/` or `index.html` references any `http(s)://` origin other than relative URLs, or if the CSP-relevant constructs (inline `<script>`, `eval`) appear (SEC-021, SEC-017). Fonts and assets are bundled.
- [ ] `web/embed.go` (`package web`) exposes `var FS embed.FS` with `//go:embed all:dist`; `web/dist/.gitkeep` keeps `go build` working before the first UI build.
- [ ] `ci-web.yml` runs install, typecheck, lint, unit tests and build on every pull request (no path filter). `make/web.mk` appends to `LINT_TARGETS`/`TEST_UNIT_TARGETS`/`GEN_TARGETS` as appropriate.
- [ ] `src/main.tsx` renders a placeholder; no feature code. `web/src/api/gen/` is owned by CARD-M1-05 and `web/src/api/client|mocks/` by CARD-M1-41.
- [ ] Dependency policy: only permissive licenses (React, Vite, TypeScript, ESLint, Vitest, i18next, react-router, TanStack Query).
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-08.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-020
- SEC-021
- SEC-080

## Out of scope
- Routing, i18n, layout (CARD-M1-42).
- API client (CARD-M1-41).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
