### Added
- End-to-end test of the M1 exit demo (`test/e2e`, `make e2e`, workflow `ci-e2e.yml`, check `e2e`): Playwright drives Chromium against a Compose stack of the real image. It reads the setup token from the server log, completes setup in the UI, signs out and in, opens the empty inventory in English, switches to Vietnamese and signs out; checks that the API answers `401 unauthenticated` without credentials and `403 csrf-check-failed` to a cookie `POST` without `X-ONM-Request` (SEC-005); and that a session left idle past the 5-minute idle timeout is refused and the UI returns to the sign-in page with its expiry notice (SEC-004) (CARD-M1-48).
- `test/e2e/stack.sh` runs the stack as its own Compose project on 127.0.0.1:18443 and blocks every new outbound connection from its containers with a `DOCKER-USER` rule; a probe container checks that a public address is reachable before the rule and not after it (PRD §6, SEC-064). Traces are uploaded when the test fails.

### Known limitations
- The session expiry test waits out the real idle timeout, whose minimum is 5 minutes, so the job takes several minutes.
- Chromium only.
