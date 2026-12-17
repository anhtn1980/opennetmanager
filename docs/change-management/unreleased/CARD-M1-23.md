### Added
- Migration `0006_scheduler_jobs.sql` creates `job` (definitions) and `job_run` (execution record and durable queue row) as SPEC-001 §4.5, with the `kind` and `status` CHECKs, the dequeue, lease, job and finished indexes and the dedupe partial unique index; `onm_maint` gets `DELETE` on `job_run` for retention (ADR-018). Snapshots `job.json` and `job_run.json` (CARD-M1-23).
- `internal/scheduler`: job kinds and run states, enqueue defaults, the check that run parameters reference credentials by id and carry no secrets, and the redaction and 4000-character limit of error text (SEC-024).
- `internal/scheduler/store`: enqueue with dedupe key, dequeue with `FOR UPDATE SKIP LOCKED` per collector and priority, lease heartbeat, re-queue of runs whose lease passed, retry with attempt limit and backoff, finish, progress, cancel request with `IsCancelRequested` (SEC-033), and batched retention of runs finished more than 90 days ago.
- Tests: eight concurrent workers execute 200 runs exactly once each; lease expiry returns a run to `queued` and locks out the old worker; retries stop at the attempt limit; one concurrent enqueue per dedupe key wins; a cancel request is visible on the worker's next heartbeat; secrets in parameters are refused and error text is redacted and cut; retention deletes in batches as `onm_maint` (`go test -tags integration ./internal/scheduler/...`).

### Known limitations
- No worker loop, cron evaluation or job definition repository yet (M2). Nothing calls `RequeueExpired` or `DeleteFinished` periodically until then.
- `job_run` foreign keys use `ON DELETE RESTRICT`, so a job definition is soft-deleted, never removed, while runs refer to it.
