### Added
- `internal/platform/maintenance` (CARD-M1-31): an in-process loop that runs its tasks once at start-up and then every hour. Each task runs under its own session advisory lock, so two server instances never run the same task at the same time; an instance that finds the lock taken skips that task for the round. A task that fails or panics never stops the others; failures are counted in `onm_maintenance_failures_total{task}`, and `onm_maintenance_duration_seconds{task}` and `onm_maintenance_rows_total{task}` record the work. Each run is logged with its duration and rows affected. Each task has a 10-minute time limit.
- Tasks registered in `internal/app/background_maintenance.go` through `app.RegisterBackground`: `partitions` (create the partitions ahead, refresh `onm_partition_count`, then drop the expired ones), `idempotency_keys` (delete expired `Idempotency-Key` rows) and `sessions` (delete sessions that expired more than 7 days ago). The deletes run on the maintenance pool (ADR-018); the advisory locks are held on the application pool so that the two maintenance connections stay free.
- The `partitions` task drops expired partitions only when the server clock and the database clock agree within 5 minutes; otherwise it creates partitions, skips the drop and reports a failure (PR #72 finding 3).
- `BackgroundDeps` carries the maintenance pool.
- Tests with a fake ticker and two instances on one database (`go test -tags integration ./internal/platform/maintenance/... ./internal/app/...`).

### Notes
- Readiness already fails when the next 3 daily or 2 monthly partitions are missing: the existing start-up check runs `partitions.Check` on every readiness probe, so this card adds no second check.
- `internal/app/deps.go` and `internal/app/app.go` are outside the card's owned paths; the change only passes the maintenance pool to background hooks.
- The `maintenance.*` job kinds arrive with the M2 scheduler (OQ-M1-16); until then the loop runs in the server process.
