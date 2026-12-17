### Added
- System information handler (CARD-M1-32): `getSystemInfo` (permission `self`) returns the build version, the contract version, the stable `instance_id` from the internal setting, the SHA-256 fingerprint of the certificate the HTTPS server presents (SEC-016), the server time and the enabled feature flags (none in M1). It is mounted by `internal/app/mount_system.go` and registers that one route.
- Integration test through the production handler chain (`go test -tags integration ./internal/api/handlers/system/...`): `getHealth` returns only `{"status":"ok"}` without authentication (SEC-001), `getReadiness` returns only its status, `getSystemInfo` refuses an anonymous caller, and every body is checked against its contract schema. The fingerprint is compared with the one the HTTPS server announces on start.

### Known limitations
- `getHealth` and `getReadiness` stay where CARD-M1-30 put them, in the composition root before the security chain; the composition root reserves both routes, so this card does not move them.
- The HTTPS server loads its certificate after the routes are mounted, and `Deps` does not carry it. The handler therefore reads the same file (the operator certificate, or `tls/server.crt` below the data directory) on first use. A fingerprint that cannot be read is returned as `null` and logged as a warning.
- The module rules entry for `internal/app/mount_system.go` was added by #128.
