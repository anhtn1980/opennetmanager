# CARD-M1-42: UI shell

## Added
- Web UI shell: React Router layout (sidebar, top bar), route slots, 404 and error pages, theme tokens with system fonts only (SEC-021).
- i18n with i18next: English and Vietnamese catalogues, a parity test, and a language switch saved through `updateMe.locale` with the browser language as fallback.
- Auth guard: routes to `/setup`, `/login` or the application from `getSetupStatus` and `getMe`; only problem code `unauthenticated` ends a session. `/login` and `/setup` are placeholders for CARD-M1-43.
- `<UntrustedText>` for device and network strings (SEC-020).
- Feature modules under `web/src/features/<name>/` plug in pages, a top-bar item, an overlay and catalogues without editing the shell.
- New runtime dependencies: `react-router` 7.18.7 and `i18next` 26.7.2 (both MIT).

## Changed outside the card's owned paths (approved by the owner, relayed by the coordinating session)
- `web/src/main.tsx` (CARD-M1-08) now mounts the shell, and nothing else.
- `web/scripts/check-dist.mjs` (CARD-M1-08) is **weaker by one narrow allowance**, in scripts only: the string literal `"http://localhost"` with nothing else inside its quotes, and `https://reactrouter.com/en/main/routers/picking-a-router.` only as the end of React Router's "must be used within a data router" message. Both come from `react-router`; the rejected shapes are tested.

## Known limitations
- The build check cannot tell React Router's bare `"http://localhost"` literal from the same literal in other code; the Content-Security-Policy is the runtime control.
- A `react-router` upgrade that rewords either string fails the build and needs a new review.
