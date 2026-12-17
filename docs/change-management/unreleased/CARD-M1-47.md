### Added
- `docs/guides/INSTALL.md`: installing the Compose deployment (requirements, `make image`, secrets, `docker compose up`), where the setup token and the TLS fingerprint appear, first login, replacing the self-signed certificate with an operator certificate through a second Compose file, upgrade (forward-only migrations; an older binary refuses a database with a migration it does not know, ADR-018), uninstall, and a summary in Vietnamese (CARD-M1-47).
- `docs/runbooks/BACKUP_RESTORE.md` (draft): `pg_dump` custom-format backup encrypted with `gpg` under a backup passphrase that is not the master key, the master key copied to a separate place, every file mode 0600 (SEC-066); restore on a new host; verification with `onm-server vault verify`, `onm-server audit verify` and a login; what is lost with the master key.
- `docs/runbooks/MASTER_KEY.md`: how `kek_id` identifies the key that wraps each entry, the rotation and loss design for M5, marked not yet automated (SEC-014).
- `deploy/test/restore-smoke.sh` (`make runbook-smoke`, workflow `ci-runbook.yml`, check `runbook`): runs the runbook's backup and restore commands against a throw-away Compose stack with a user, audit records and the vault's key-check entry; checks the file modes, that the archive does not open without its passphrase, that `vault verify` and `audit verify` pass after the restore with the same key id, that both accounts log in, and that `vault verify` fails with a wrong master key.

### Known limitations
- Backup and restore are manual commands until the M5 tooling; nothing schedules or rotates backups.
- The only vault entry in M1 is the key-check entry the server writes at its first start: no API or test hook stores other secrets yet, so the smoke test checks that entry.
- A restored server generates a new self-signed certificate, with a new fingerprint.
