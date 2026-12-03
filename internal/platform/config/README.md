# internal/platform/config

One typed configuration for `onm-server` (CARD-M1-09). `config.Load()` merges, lowest first:

1. the defaults below;
2. the YAML file named by `ONM_CONFIG` (optional; if named, it must be readable);
3. `ONM_*` environment variables. An empty variable counts as unset.

`LoadWith` takes the file path, environment and warning writer explicitly (tests, `--config` flags).

Dotted keys are nested YAML mappings:

```yaml
env: prod
db:
  app:
    dsn_file: /run/secrets/onm_db_app_dsn
master_key:
  file: /run/secrets/onm_master_key
tls:
  hosts: [onm.example.net, 192.0.2.10]
```

## Rules

- Unknown or duplicate YAML keys and unknown `ONM_*` variables are errors. `ONM_TEST_*` and `ONM_PLUGIN_*` belong to the test harness and the plugin protocol and are ignored.
- All problems are reported together as a `*ValidationError`. Errors never repeat configuration values; an unknown key or variable name is shown only if it looks like a name.
- Database DSNs are secrets. Outside `env=dev` they are accepted only through `dsn_file` / `*_DSN_FILE` (SEC-075); a plain value is rejected from the YAML file and from the environment. Surrounding whitespace in the file is trimmed.
- Setting a DSN in the environment (either form) replaces both forms from the YAML file. Giving both forms in the same source is an error.
- No DSN is mandatory here, because commands need different roles: check `Database.<Role>.Value.IsSet()`.
- The master key file is only located here; loading and permission checks belong to the vault (CARD-M1-15). `ONM_MASTER_KEY` is rejected outside `env=dev` and warns at every start (SEC-013).
- Secrets are `config.Secret`: printing, logging and marshalling show `[redacted]`; only `Reveal()` returns the value. `Config.Redacted()` dumps the effective configuration and shows file paths only if absolute, so key material pasted into a path key stays hidden. Formatting `Config` in other ways still includes the path strings.

## Keys

The table is generated from `keys.go`: run `go generate ./internal/platform/config` after changing it (a test fails if it is stale).

<!-- BEGIN KEYS (go generate) -->
| YAML key | Environment variable | Default | Description |
|---|---|---|---|
| `env` | `ONM_ENV` | `prod` | Deployment environment: `prod`, `dev` or `test`. |
| `data_dir` | `ONM_DATA_DIR` | `/var/lib/onm` | Writable directory for server data, including generated TLS material. |
| `listen.https` | `ONM_LISTEN_HTTPS` | `:8443` | HTTPS listener (UI and API). |
| `listen.http_redirect` | `ONM_LISTEN_HTTP_REDIRECT` | `:8080` | HTTP listener that only redirects to HTTPS. |
| `listen.management` | `ONM_LISTEN_MANAGEMENT` | `:9100` | Management listener for `/metrics`. Never publish it. |
| `tls.cert_file` | `ONM_TLS_CERT_FILE` | — | Operator certificate (PEM). Set together with `tls.key_file`; empty means self-signed. |
| `tls.key_file` | `ONM_TLS_KEY_FILE` | — | Operator private key (PEM) file path. |
| `tls.hosts` | `ONM_TLS_HOSTS` | `localhost,127.0.0.1,::1` | Names and IPs in the generated certificate (list, or comma-separated). |
| `http.shutdown_timeout` | `ONM_HTTP_SHUTDOWN_TIMEOUT` | `15s` | Graceful shutdown limit, 1s to 5m. |
| `master_key.file` | `ONM_MASTER_KEY_FILE` | — | Path of the vault master key file (Docker secret). |
| `log.level` | `ONM_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `log.format` | `ONM_LOG_FORMAT` | `json` | Only `json` is supported. |
| `session.idle_timeout` | `ONM_SESSION_IDLE_TIMEOUT` | `30m` | Session idle timeout, 5m to 120m in whole minutes, at most the absolute timeout. |
| `session.absolute_timeout` | `ONM_SESSION_ABSOLUTE_TIMEOUT` | `12h` | Session absolute timeout, 1h to 24h in whole hours. |
| `telemetry.update_check` | `ONM_TELEMETRY_UPDATE_CHECK` | `false` | Opt-in update check. Nothing phones home by default. |
| `db.owner.dsn` | `ONM_DB_OWNER_DSN` | — | DSN of the `onm_owner` role as a plain value. Rejected unless `env=dev`. |
| `db.owner.dsn_file` | `ONM_DB_OWNER_DSN_FILE` | — | File containing the DSN of the `onm_owner` role. |
| `db.app.dsn` | `ONM_DB_APP_DSN` | — | DSN of the `onm_app` role as a plain value. Rejected unless `env=dev`. |
| `db.app.dsn_file` | `ONM_DB_APP_DSN_FILE` | — | File containing the DSN of the `onm_app` role. |
| `db.maint.dsn` | `ONM_DB_MAINT_DSN` | — | DSN of the `onm_maint` role as a plain value. Rejected unless `env=dev`. |
| `db.maint.dsn_file` | `ONM_DB_MAINT_DSN_FILE` | — | File containing the DSN of the `onm_maint` role. |
| — | `ONM_MASTER_KEY` | — | The master key itself. `env=dev` only; warns at every start. |
| — | `ONM_CONFIG` | — | Path of the optional YAML file. |
<!-- END KEYS -->
