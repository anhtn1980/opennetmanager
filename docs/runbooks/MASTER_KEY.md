# Vault master key: rotation and loss

- **Status:** design. **Not yet automated:** M1 stores the key id on every vault entry and the library can re-wrap entries under a new key, but no command or setting drives a rotation. The tooling arrives in M5 (SPEC-004 SEC-014).
- **Applies to:** the Docker Compose reference deployment ([`deploy/compose`](../../deploy/compose/README.md)); the key is `deploy/compose/secrets/master_key`.
- **Spec:** SPEC-004 SEC-012, SEC-013, SEC-014, SEC-066; ADR-008; SPEC-001 §4.4 (`vault_entry`).

## How the key is used

Every secret in the vault has its own random data key (DEK). The DEK is encrypted ("wrapped") with a key-encryption key (KEK) that the server derives from the master key with HKDF-SHA-256. Each `vault_entry` row records the id of the KEK that wraps its DEK in `kek_id`, for example `v1-3f9a0c…`; the id is derived from the master key too, so two different master keys never share an id.

See which keys the stored entries need:

```sh
compose="docker compose -f deploy/compose/compose.yaml"
$compose exec -T postgres psql -U postgres -d onm -Atc "SELECT kek_id, count(*) FROM onm.vault_entry GROUP BY kek_id"
```

On an M1 server that prints one line: one key id and the count of entries (at least the key-check entry the server writes at its first start). The restore smoke test ([`deploy/test/restore-smoke.sh`](../../deploy/test/restore-smoke.sh)) runs this query before the backup and after the restore and checks that the key id did not change.

What M1 provides today:

| Piece | State |
|---|---|
| `kek_id` on every entry | Done (migration 0005). |
| Re-wrap of DEKs under a new KEK without touching the secrets (`internal/vault` `Rewrap`) | Library only, covered by tests. |
| Opening entries wrapped by an older key while a rotation runs (`Options.Previous`) | Library only. |
| A setting for a previous master key, a `vault rotate` command, a rotation audit event | **Not built** (M5). |
| `onm-server vault verify`: decrypts every entry with the configured key | Done; use it after any key change. |

## Rotation (design for M5)

Rotate when the key may have been exposed, when someone who had access to it leaves, or on a schedule you set. The design, so that a rotation needs no downtime:

1. Back up first ([BACKUP_RESTORE.md](BACKUP_RESTORE.md)), including the **current** master key.
2. Generate the new key the way `bootstrap-secrets.sh` does (32 random bytes as hex, owned by the server user, mode 0400) and give the server both keys: the new one as the current key, the old one as a previous key.
3. The server re-wraps every DEK under the new KEK (`Rewrap`), entry by entry; the encrypted secrets themselves do not change. New and rotated secrets are wrapped with the new key from the moment it is configured. Entries still wrapped by the old key keep opening with the previous key, so nothing stops working during the run.
4. When the `kek_id` query above shows only the new key id, `vault verify` passes with the new key alone. Then remove the old key from the server's configuration, back up the new key to its own place, and destroy the old key's copies after the retention of the backups that still need it.
5. An audit record marks the start and the end of the rotation.

Until M5, **do not** replace `master_key` on a running deployment: the server would start with a key that cannot open the existing entries, and `vault verify` would fail.

## Loss

If the master key is lost and no copy exists, the stored secrets cannot be recovered by anyone (SEC-014). The rest of the database is unaffected. The design for starting over:

1. Confirm the loss: every copy is gone, and `vault verify` with every candidate key reports failures.
2. Record the incident (who, when, which copies).
3. Generate a new master key and configure it as the current key.
4. Delete the entries the old key wrapped, so that nothing pretends to hold a usable secret, and keep their ids so the owners of each secret know what to re-enter.
5. Have the owners re-enter every secret: device credentials, notification secrets, and MFA enrolment for users who had it.
6. `vault verify` passes with the new key; back it up as in BACKUP_RESTORE.md.

Steps 4 and 5 need tooling that does not exist yet (M5): today there is no command that deletes vault entries or lists their owners, and no supported way to change the key of a running deployment. On an M1 server the vault holds only the key-check entry, so a lost key costs no user data; the safe course is a new deployment with a new key, or a restore of a backup made with a key you still have.

## Protecting the key

- One file, `deploy/compose/secrets/master_key`, owned by uid 65532, mode 0400; the server refuses any other owner and any mode other than 0400 or 0600.
- Never in an environment variable outside `ONM_ENV=dev`, never in `.env`, never in the repository (SEC-013).
- One copy apart from the database backups, as in BACKUP_RESTORE.md, and never on the same share (SEC-066).
