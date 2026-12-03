### Added
- Configuration loader `internal/platform/config` (CARD-M1-09): optional YAML file (`ONM_CONFIG`) overridden by `ONM_*` environment variables, unknown keys rejected, all problems reported at once, redacted dump and a generated key reference in the package README.
- New direct dependency `gopkg.in/yaml.v3` (M1_PLAN §14 allow-list).

### Security
- Database DSNs are accepted as plain values only in `env=dev`; otherwise through `*_FILE` secrets (SEC-075). `ONM_MASTER_KEY` is rejected outside `env=dev` and logs a warning at every start (SEC-013). Telemetry is off by default (SEC-064).
