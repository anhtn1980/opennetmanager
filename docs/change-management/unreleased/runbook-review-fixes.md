# Backup and restore runbook: review fixes

Follow-up to CARD-M1-47 (PR #156), from review findings on that PR.

- **Backups no longer overwrite each other.** Each run writes
  `onm-<UTC time>-<pid>.dump.gpg` and its `.sha256`, and stops before
  dumping if the name is taken, so a scheduled backup keeps
  the earlier archives that the retention rule relies on. The encryption step
  drops `--yes`, so gpg refuses to replace an existing archive.
- **Restore checks the archive before it touches the database.** After the
  checksum, the runbook decrypts the archive once to `/dev/null`; gpg's
  integrity check fails on an altered archive before `pg_restore` runs. The
  checksum alone only catches damage, because it sits next to the archive.
- **Same-host restore.** `bootstrap-secrets.sh` refuses to overwrite
  secrets, so a restore on the original host first moves `secrets/` out of
  the source tree, keeps its `.gitignore` in the new directory, and removes
  the old files only after Verify passes.
- `deploy/test/restore-smoke.sh` follows the new commands, checks that a
  second backup keeps the first, that a byte-altered archive fails the
  decryption check, and that bootstrap works once old secrets are moved aside.
