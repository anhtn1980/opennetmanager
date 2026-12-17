### Added
- Docker Compose reference deployment in `deploy/compose/` (CARD-M1-46; SEC-013, SEC-073, SEC-074, SEC-075): `onm-server` as uid 65532 with a read-only root, all capabilities dropped except `NET_RAW`, `no-new-privileges`, a tmpfs `/tmp` and a volume for `/var/lib/onm`; PostgreSQL 16 pinned by digest, on an internal network, with no published port. Only 8443 and 8080 are published; 9100 is not.
- `bootstrap-secrets.sh` generates the master key, the three DSNs and the PostgreSQL passwords with `openssl rand` into `deploy/compose/secrets/` (ignored by git), mode 0400 and owned by the container user that reads each one, and refuses to overwrite any existing secret. They reach the containers as Docker secrets only.
- `initdb/10-onm-roles.sh` creates the `onm_*` roles, gives `onm_owner`, `onm_app` and `onm_maint` `LOGIN` and their passwords from the secrets, grants `onm_maint` to `onm_owner` and makes `onm_owner` the database owner (ADR-018, OQ-M1-08).
- `onm-server healthcheck`: calls `/health` on the server's own loopback HTTPS listener and exits 0 on `200`, for the container health check (the image has no shell or HTTP client). It refuses any address that is not loopback or a wildcard.
- `make compose-secrets`, `compose-up`, `compose-check`, `compose-logs`, `compose-down`; `ci-compose.yml` (check name `compose`) builds the image, starts the stack, checks the container settings with `docker inspect`, `/health` and `/ready` within 60 s, the redirect and the first-start log, and tears it down, on every pull request.

### Known limitations
- The secrets bootstrap runs as root so that it can set the owners; rootless Docker with remapped user ids needs `ONM_SERVER_UID` and `ONM_POSTGRES_UID` set to the mapped ids.
- Host ports must stay 8443 and 8080 until the redirect port can be configured (#75).
- `cmd/onm-server/cmd_healthcheck.go` is outside the card's owned paths; it adds a command and changes nothing else.
- Whether `NET_RAW` is effective for the non-root server process depends on the runtime; it is granted as the card asks and used once ICMP checks exist.
