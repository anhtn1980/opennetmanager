# Docker Compose reference deployment

`onm-server` and PostgreSQL 16 on one host, with generated secrets (CARD-M1-46;
ADR-009; SPEC-004 SEC-013, SEC-073, SEC-074, SEC-075). The install guide
(CARD-M1-47) builds on this directory.

## Start

From the repository root, with Docker Compose v2 and `openssl`:

```sh
make image                                   # builds onm-server:dev
sudo deploy/compose/bootstrap-secrets.sh     # once; refuses to overwrite
cp deploy/compose/.env.example deploy/compose/.env   # optional, see below
docker compose -f deploy/compose/compose.yaml up -d
docker compose -f deploy/compose/compose.yaml logs onm-server
```

The first start prints the TLS certificate fingerprint (`tls_certificate_sha256`)
and a one-time setup token. Open `https://<host>:8443/`, check that the browser
shows the same fingerprint, and enter the token to create the first
administrator. A restart before setup is finished prints a new token.

The same steps as make targets: `make image compose-secrets compose-up
compose-check`, and `make compose-down` to remove the stack and its volumes.

## What runs

| Service | Image | Published | Hardening |
|---|---|---|---|
| `onm-server` | `onm-server:dev` (`ONM_IMAGE`), built from `deploy/docker/Dockerfile` | 8443 (HTTPS), 8080 (redirect to HTTPS) | uid 65532, read-only root, all capabilities dropped except `NET_RAW`, `no-new-privileges`, tmpfs `/tmp`, volume `onm-data` for `/var/lib/onm` (TLS material) |
| `postgres` | `postgres:16.16-trixie`, pinned by digest | nothing | internal network only, all capabilities dropped except those the entrypoint needs to drop to the `postgres` user, `no-new-privileges`, volume `pgdata` |

The management listener (9100, `/metrics`) is never published. PostgreSQL sits
on the `backend` network, which has no route out; only `onm-server` reaches it.
The server's health check runs `onm-server healthcheck`, which calls `/health`
on its own loopback HTTPS listener (the image has no shell or HTTP client).

## Secrets

`bootstrap-secrets.sh` writes eight files into `secrets/` (ignored by git), each
32 random bytes as hex, mode 0400:

| File | Read by | Owner |
|---|---|---|
| `master_key` | server (`ONM_MASTER_KEY_FILE`) | 65532 |
| `db_owner_dsn`, `db_app_dsn`, `db_maint_dsn` | server (`ONM_DB_*_DSN_FILE`) | 65532 |
| `postgres_password` | PostgreSQL superuser, initialisation only | 999 |
| `db_owner_password`, `db_app_password`, `db_maint_password` | `initdb/10-onm-roles.sh` | 999 |

It runs as root because each file must belong to the user of the container that
reads it, and the server refuses a master key owned by anyone else. Docker
Compose mounts the files as Docker secrets under `/run/secrets/`; no secret is
passed in an environment variable.

**Back up `secrets/master_key`.** Without it the stored device credentials
cannot be decrypted. The DSN and password files can be regenerated together
with a new database only.

## Database roles

On first initialisation of the `pgdata` volume, `initdb/10-onm-roles.sh`
creates `onm_owner`, `onm_app`, `onm_maint` and `onm_readonly`, gives the first
three `LOGIN` and their passwords, grants `onm_maint` to `onm_owner` and makes
`onm_owner` the owner of the `onm` database (ADR-018, OQ-M1-08). The server
applies migrations as `onm_owner` at start. The script does not run again on an
existing volume: changing a password means `ALTER ROLE` in the database and a
new DSN file.

## Settings (`.env`)

Compose reads `deploy/compose/.env`; `.env.example` lists the variables. None
of them is a secret and none is passed to the server as-is.

- `ONM_TLS_HOSTS`: add the name or address that browsers use for this host, so
  that the generated certificate covers it.
- `ONM_PUBLISH_ADDRESS`, `ONM_HTTPS_PORT`, `ONM_HTTP_PORT`: where to publish.
  Keep the ports at 8443 and 8080: the redirect listener sends browsers to the
  port the server listens on, and no setting changes that port yet (#75).

## Checks

`check.sh` (`make compose-check`) inspects the running containers: read-only
root, capabilities, `no-new-privileges`, user, tmpfs, volume, published ports
(none for PostgreSQL, none for 9100), internal network; then `/health` and
`/ready` within 60 seconds of the server's start, the redirect, and the
fingerprint and setup token in the log. `ci-compose.yml` runs the whole cycle on
every pull request.
