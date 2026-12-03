### Added
- CARD-M1-08: `web/` project (Vite 7, React 19, TypeScript strict, Vitest) with a placeholder entry point and a committed npm lockfile (SEC-080).
- ESLint rules, applied to every script extension, that forbid raw HTML sinks, `eval`/`new Function` and literal UI text in components, each proven by a fixture (SEC-020).
- Build output check that rejects foreign origins, inline scripts/styles, `data:` URLs and `eval` (SEC-021, SEC-017).
- `web/embed.go`, which embeds `web/dist` into Go, `make/web.mk` and the `ci-web` workflow (check name `web`).
