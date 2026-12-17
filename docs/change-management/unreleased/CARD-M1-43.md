### Added
- Web UI authentication screens in `web/src/features/auth` (CARD-M1-43), in English and Vietnamese:
  - `/setup`: the one-time setup token from the server console, username, display name and new password with live hints (length, not the username, both entries match). The token is never stored.
  - `/login`: generic "username or password is not correct" for `login-failed` (SEC-003), a throttled message with the delay when the server sends `retry_after_seconds`, and a notice after a session expired.
  - `/account/password`: change password with the current password (SEC-004: the server revokes the other sessions).
  - Top bar: change password link and sign out. A failed sign-out other than an already ended session keeps the user signed in and says so.
  - Step-up dialog registered with the API client (SEC-011): a modal password prompt; the client sends `stepUp` and retries the refused call once; Cancel or Escape sends nothing.
- Messages come from the problem `code`, never from server text. Password inputs are uncontrolled: a password is read once at submit and the input is emptied before the request is sent; no password or token is kept in React state or browser storage.
- Tests: problem code mapping, password hints, the form readers, the step-up prompt with the real API client (prompt, `stepUp`, one retry; cancel), every action against the fake API, the rendered screens (labels, `autocomplete`, autofocus, focus order, no `value` in the markup), translations, and a check that no auth module touches browser storage (`npm test` in `web/`).

### Known limitations
- The server does not yet send `Retry-After` or `retry_after_seconds` on `rate-limited`, so the login screen shows the message without a delay until it does.
- Keyboard behaviour is checked on the rendered markup (document order, no positive `tabindex`, autofocus, native `<dialog>` with `showModal`); there is no DOM test environment in the project to press keys.
