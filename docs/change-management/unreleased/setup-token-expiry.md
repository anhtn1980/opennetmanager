# Setup token expires after 24 hours

Owner decision on Q-M1-SEC-1 (M1 security evidence, gap G-3).

### Changed
- The first-run setup token is refused from 24 hours after it was issued. The console notice prints the expiry time in UTC and says to restart the server for a new token. An expired token gets the same `setup-token-invalid` answer as a wrong one; the audit record gives the reason `expired`. The expiry is kept in the new internal setting `setup.token_expires_at` and cleared when setup completes.
- `docs/guides/INSTALL.md` explains how to get a new token after it expires (`docker compose … restart onm-server`, then read the log).
- `docs/security/M1_SEC_EVIDENCE.md`: G-3 and Q-M1-SEC-1 closed.
- The setup page's help text and its invalid-token message say the token expires after 24 hours and that a restart gives a new one (English and Vietnamese).
