# Backup and restore (Compose deployment)

- **Status:** draft. The commands below are manual; backup and restore tooling, including an encrypted archive command, arrives in M5 (SPEC-004 SEC-066, SEC-067).
- **Applies to:** the Docker Compose reference deployment in [`deploy/compose`](../../deploy/compose/README.md), installed as in [INSTALL.md](../guides/INSTALL.md).
- **Tested by:** [`deploy/test/restore-smoke.sh`](../../deploy/test/restore-smoke.sh) (`make runbook-smoke`, workflow `ci-runbook.yml`, check `runbook`) on every pull request. It runs every command on this page against a throw-away stack, with the variables below pointing at its own directories.
- **Spec:** SPEC-004 SEC-014, SEC-066; SPEC-001 §5 (a restore must show that the vault decrypts); ADR-008, ADR-009.

## What a backup is

A backup has two parts, and they are kept apart:

| Part | What it holds | Where it goes |
|---|---|---|
| Database archive `onm-<time>-<pid>.dump.gpg` and its checksum `onm-<time>-<pid>.dump.gpg.sha256` | Everything in PostgreSQL: users, roles, settings, audit records, and the vault entries, whose secrets are encrypted under the master key. A `pg_dump` custom-format archive, encrypted with a **backup passphrase**. | The backup share. |
| Master key `onm-master-key` | `deploy/compose/secrets/master_key`, the key that decrypts the vault. | Somewhere else: offline media in a safe, or a password manager. **Never on the same share as the archive.** |

The backup passphrase is not the master key and is not stored with either part (keep it in the password manager). Someone who gets the archive alone cannot read it; someone who gets the archive and its passphrase can read the database but not the stored device credentials; only the master key opens those (SEC-066).

Not in a backup, and not needed for a restore:

- The other files in `deploy/compose/secrets/` (database role passwords and DSNs). A restore generates new ones.
- The `onm-data` volume: the generated TLS certificate and key. A restored server generates a new certificate with a **new fingerprint**; tell your users. An operator certificate (see INSTALL.md) is restored from wherever you keep it.

## Before you start

Run the commands from the repository root of the deployment, in a POSIX shell. Set these once per shell; the rest of the page uses them:

```sh
compose="docker compose -f deploy/compose/compose.yaml"
backup_dir=/srv/backup/onm               # the backup share
key_dir=/media/onm-key                   # a different place: offline media
passphrase_file=$HOME/.onm-backup-passphrase   # mode 0600; the passphrase also lives in your password manager
```

`backup_dir` and `key_dir` must not be the same share. `passphrase_file` holds one line, a long random passphrase that is not the master key, for example the output of `openssl rand -base64 32`.

## Back up

1. Make every file this shell creates mode 0600:

   ```sh
   umask 077
   mkdir -p "$backup_dir" "$key_dir"
   ```

2. Name this backup after the time it starts and the shell's process id, so that each run, even two started in the same second, writes new files and older archives stay. Stop if the name is taken, before any plain dump is written:

   ```sh
   name="$backup_dir/onm-$(date -u +%Y%m%dT%H%M%SZ)-$$"
   [ ! -e "$name.dump" ] && [ ! -e "$name.dump.gpg" ] || { echo "$name exists" >&2; exit 1; }
   ```

3. Dump the database. The server keeps running; `pg_dump` takes a consistent snapshot.

   ```sh
   $compose exec -T postgres pg_dump -U postgres -d onm --format=custom > "$name.dump"
   ```

4. Encrypt the dump with the backup passphrase, remove the plain dump, and record a checksum:

   ```sh
   gpg --batch --pinentry-mode loopback --passphrase-file "$passphrase_file" --symmetric --cipher-algo AES256 --output "$name.dump.gpg" "$name.dump"
   rm "$name.dump"
   sha256sum "$name.dump.gpg" > "$name.dump.gpg.sha256"
   ```

   Without `--yes`, `gpg` refuses to overwrite an existing archive. The checksum catches a damaged copy; it sits next to the archive, so it does not prove that nobody changed both. The encryption does: `gpg` refuses an archive that was altered (Restore, step 4).

5. Copy the master key to its own place (it is readable only by the server user, so this needs `sudo`):

   ```sh
   sudo install -m 0600 -o "$(id -u)" -g "$(id -g)" deploy/compose/secrets/master_key "$key_dir/onm-master-key"
   ```

   The master key changes only when you replace it, so this copy stays valid until then; copy it again after any change (see [MASTER_KEY.md](MASTER_KEY.md)). Check that you can read the copy back before you rely on it.

6. Check the modes: `ls -l "$backup_dir" "$key_dir"` shows `-rw-------` for every file.

Keep several archives (for example daily for a week and weekly for a month). Each run adds three files; this page does not delete old ones.

## Restore

These steps rebuild the deployment on a new host, or on the same host after `docker compose down --volumes`. They need an archive, its checksum, its passphrase and the master key.

1. Install the same version as the archive (INSTALL.md, steps 1 to 3: get the source, `make image`, `sudo deploy/compose/bootstrap-secrets.sh`). Do **not** start the stack yet: a server that starts on an empty database runs first-run setup and writes a new key-check entry.

   On the same host, `deploy/compose/secrets/` still holds the old files, and `bootstrap-secrets.sh` refuses to overwrite any of them. Move them out of the source tree first, keep the directory's `.gitignore` so that Git never picks up the new secrets, and delete the old files only after the checks under Verify have passed:

   ```sh
   old=/root/onm-secrets-before-restore-$(date -u +%Y%m%dT%H%M%SZ)
   sudo mv deploy/compose/secrets "$old"
   sudo mkdir -m 0700 deploy/compose/secrets
   sudo cp "$old/.gitignore" deploy/compose/secrets/
   sudo deploy/compose/bootstrap-secrets.sh
   ```

2. Put the backed-up master key in place of the one `bootstrap-secrets.sh` generated:

   ```sh
   sudo install -m 0400 -o 65532 -g 65532 "$key_dir/onm-master-key" deploy/compose/secrets/master_key
   ```

3. Choose the archive (here the newest) and check it:

   ```sh
   archive=$(ls -t "$backup_dir"/onm-*.dump.gpg | head -n 1)
   sha256sum -c "$archive.sha256"
   ```

4. Check that the archive decrypts and has not been altered. `gpg` checks the archive's integrity only at the end, after it has written out the data, and in a pipe the shell reports only the last command's status. So decrypt once without keeping anything, and go on only if this exits 0:

   ```sh
   gpg --batch --pinentry-mode loopback --passphrase-file "$passphrase_file" --decrypt "$archive" > /dev/null
   ```

   A message such as `encrypted message has been manipulated` or `decryption failed`, or any non-zero exit status, means: stop and take another archive.

5. Start PostgreSQL alone. Its first start creates the `onm_*` roles with the new passwords.

   ```sh
   $compose up -d --wait postgres
   ```

6. Decrypt the archive straight into `pg_restore`, so the plain dump never touches the disk:

   ```sh
   gpg --batch --pinentry-mode loopback --passphrase-file "$passphrase_file" --decrypt "$archive" | $compose exec -T postgres pg_restore -U postgres -d onm --exit-on-error
   ```

7. Start the server. It applies any migration newer than the archive (forward only) and then serves.

   ```sh
   $compose up -d onm-server
   ```

## Verify

Run all three checks before you tell anyone the restore is done.

1. The vault decrypts with this master key (SPEC-001 §5):

   ```sh
   $compose exec -T onm-server /onm-server vault verify
   ```

   It prints `Vault entries: N; decrypted N; failed 0; external 0.` and exits 0. Any `failed` count above 0, or exit status 1, means the master key is not the one the archive was written with: stop, find the right key, and do not let anyone re-enter credentials yet.

2. The audit hash chain is intact:

   ```sh
   $compose exec -T onm-server /onm-server audit verify
   ```

   It prints `Audit hash chain verified.` and exits 0.

3. Log in at `https://<host>:8443/` with an administrator account from before the backup. The server has a new self-signed certificate: compare its fingerprint with the `tls_certificate_sha256` line of `$compose logs onm-server`.

Sessions from before the backup are in the archive; users may stay logged in on a restored server until those sessions expire. Change passwords if the backup was taken because of a compromise.

## If the master key is lost

Nothing can recover it: the vault entries are encrypted with keys derived from it, and no copy exists anywhere else (SEC-014). With the database archive but without the key:

- Users, roles, settings, sites, inventory and the audit trail restore normally.
- Every stored secret is unreadable: in M1 that is the vault's key-check entry only; from later milestones on it includes device credentials (SNMP, SSH, API), notification secrets and MFA seeds. Each of those has to be entered again.
- `vault verify` reports every entry as failed. The procedure for starting over with a new key is in [MASTER_KEY.md](MASTER_KEY.md#loss); it is not yet automated.

## Known limitations (M1)

- No backup command, no schedule, no retention: everything above is manual until M5.
- The restore does not yet report the administrators, API tokens and plugins it brings back (SEC-067, M5).
- The procedure is for the Compose deployment; other deployments need the same two parts and the same checks, with their own commands.
