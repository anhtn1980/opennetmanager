# CARD-M1-42: UI shell

## Added
- Web UI shell: React Router layout (sidebar, top bar), route slots, 404 and error pages, theme tokens with system fonts only (SEC-021).
- i18n with i18next: English and Vietnamese catalogues, a parity test, and a language switch saved through `updateMe.locale` with the browser language as fallback.
- Auth guard: routes to `/setup`, `/login` or the application from `getSetupStatus` and `getMe`; only problem code `unauthenticated` ends a session. `/login` and `/setup` are placeholders for CARD-M1-43.
- `<UntrustedText>` for device and network strings (SEC-020).
- Feature modules under `web/src/features/<name>/` plug in pages, a top-bar item, an overlay and catalogues without editing the shell.
- New runtime dependencies: `react-router` 7.18.7 and `i18next` 26.7.2 (both MIT).

## Known limitations
- `web/src/main.tsx` (owned by CARD-M1-08) still renders the placeholder, so the shell is not mounted in the built UI yet.
- A build that mounts the shell fails `web/scripts/check-dist.mjs` on two `react-router` strings; the owner decides how to handle them.
