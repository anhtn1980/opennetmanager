-- Job definitions and job runs (SPEC-001 §3.6, §4.5, ADR-004). job_run is the
-- execution record and the durable queue row: workers take queued runs with
-- SELECT … FOR UPDATE SKIP LOCKED and hold them under a lease. Grants come from
-- the default privileges of 0001; retention adds DELETE for onm_maint (ADR-018).

-- +migrate Up

CREATE TABLE onm.job (
  id              uuid PRIMARY KEY,
  site_id         uuid NOT NULL CONSTRAINT fk_job__site_id REFERENCES onm.site (id) ON DELETE RESTRICT,
  kind            text NOT NULL CONSTRAINT ck_job__kind CHECK (kind IN ('discovery.scope', 'discovery.device',
    'poll.availability', 'poll.interfaces', 'poll.health', 'sightings.l2l3', 'config.backup', 'notify.deliver',
    'maintenance.retention', 'maintenance.rollup', 'maintenance.partitions', 'report.generate')),
  name            text NOT NULL,
  target_type     text,
  target_id       uuid,
  target_selector jsonb,
  schedule        text,
  "interval"      interval,
  params          jsonb NOT NULL DEFAULT '{}',
  enabled         boolean NOT NULL DEFAULT true,
  timeout         interval NOT NULL DEFAULT '30 minutes',
  max_attempts    smallint NOT NULL DEFAULT 3 CONSTRAINT ck_job__max_attempts CHECK (max_attempts >= 1),
  created_by      uuid CONSTRAINT fk_job__created_by REFERENCES onm.app_user (id) ON DELETE RESTRICT,
  deleted_at      timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT ck_job__schedule_or_interval CHECK (schedule IS NULL OR "interval" IS NULL)
);
CREATE INDEX ix_job__enabled_kind ON onm.job (kind) WHERE enabled AND deleted_at IS NULL;
COMMENT ON TABLE onm.job IS 'Persisted job definitions: what, where and when (SPEC-001 §4.5, ADR-004). Owner module: scheduler.';
COMMENT ON COLUMN onm.job.target_type IS 'Kind of target, for example discovery_scope, device or tag.';
COMMENT ON COLUMN onm.job.target_selector IS 'Selector for several targets, for example {"tags":["core"]}.';
COMMENT ON COLUMN onm.job.schedule IS 'Five-field cron expression evaluated in site.timezone; NULL means on demand only.';
COMMENT ON COLUMN onm.job."interval" IS 'Alternative to schedule for polls, for example 60 seconds.';
COMMENT ON COLUMN onm.job.params IS 'Kind-specific parameters. Credentials are referenced by id only, never stored here (SEC-024).';
COMMENT ON COLUMN onm.job.deleted_at IS 'Soft delete: runs keep referring to the definition.';
COMMENT ON COLUMN onm.job.updated_at IS 'Maintained by the repository; strictly increasing per row, so it serves as the row version.';

CREATE TABLE onm.job_run (
  id                  uuid PRIMARY KEY,
  job_id              uuid CONSTRAINT fk_job_run__job_id REFERENCES onm.job (id) ON DELETE RESTRICT,
  site_id             uuid NOT NULL CONSTRAINT fk_job_run__site_id REFERENCES onm.site (id) ON DELETE RESTRICT,
  collector_id        uuid NOT NULL CONSTRAINT fk_job_run__collector_id REFERENCES onm.collector (id) ON DELETE RESTRICT,
  kind                text NOT NULL CONSTRAINT ck_job_run__kind CHECK (kind IN ('discovery.scope', 'discovery.device',
    'poll.availability', 'poll.interfaces', 'poll.health', 'sightings.l2l3', 'config.backup', 'notify.deliver',
    'maintenance.retention', 'maintenance.rollup', 'maintenance.partitions', 'report.generate')),
  status              text NOT NULL CONSTRAINT ck_job_run__status CHECK (status IN ('queued', 'running', 'succeeded',
    'failed', 'cancelled', 'timed_out')),
  priority            smallint NOT NULL DEFAULT 100,
  run_after           timestamptz NOT NULL DEFAULT now(),
  attempt             smallint NOT NULL DEFAULT 0 CONSTRAINT ck_job_run__attempt CHECK (attempt >= 0),
  max_attempts        smallint NOT NULL CONSTRAINT ck_job_run__max_attempts CHECK (max_attempts >= 1),
  lease_owner         text,
  lease_expires_at    timestamptz,
  started_at          timestamptz,
  finished_at         timestamptz,
  params              jsonb NOT NULL DEFAULT '{}',
  progress            jsonb,
  stats               jsonb,
  error               text CONSTRAINT ck_job_run__error CHECK (char_length(error) <= 4000),
  requested_by        uuid CONSTRAINT fk_job_run__requested_by REFERENCES onm.app_user (id) ON DELETE RESTRICT,
  correlation_id      text NOT NULL,
  dedupe_key          text,
  cancel_requested_at timestamptz,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_job_run__dequeue ON onm.job_run (collector_id, priority, run_after) WHERE status = 'queued';
CREATE INDEX ix_job_run__lease ON onm.job_run (lease_expires_at) WHERE status = 'running';
CREATE INDEX ix_job_run__job ON onm.job_run (job_id, created_at DESC);
CREATE INDEX ix_job_run__finished ON onm.job_run (finished_at) WHERE finished_at IS NOT NULL;
CREATE UNIQUE INDEX ux_job_run__dedupe_key ON onm.job_run (dedupe_key) WHERE status IN ('queued', 'running');
COMMENT ON TABLE onm.job_run IS 'One execution of a job, and its durable queue row (SPEC-001 §3.6, §4.5, ADR-004). Finished runs are kept 90 days. Owner module: scheduler.';
COMMENT ON COLUMN onm.job_run.job_id IS 'Definition the run came from; NULL for an ad-hoc run.';
COMMENT ON COLUMN onm.job_run.collector_id IS 'Collector that executes the run; the dequeue index is per collector.';
COMMENT ON COLUMN onm.job_run.kind IS 'Copied from the job.';
COMMENT ON COLUMN onm.job_run.priority IS 'Lower runs first.';
COMMENT ON COLUMN onm.job_run.run_after IS 'Earliest time the run may start; pushed back on retry.';
COMMENT ON COLUMN onm.job_run.attempt IS 'Number of times a worker has taken the run.';
COMMENT ON COLUMN onm.job_run.lease_owner IS 'Worker or collector instance that holds the run.';
COMMENT ON COLUMN onm.job_run.lease_expires_at IS 'A running run whose lease has passed is returned to the queue.';
COMMENT ON COLUMN onm.job_run.params IS 'Effective parameters. Credentials are referenced by id only (SEC-024).';
COMMENT ON COLUMN onm.job_run.progress IS 'Progress {done, total, phase} for live updates.';
COMMENT ON COLUMN onm.job_run.stats IS 'Result counters, for example {hosts_probed, devices_found}.';
COMMENT ON COLUMN onm.job_run.error IS 'Last error, redacted and cut to 4000 characters by the writer (SEC-024).';
COMMENT ON COLUMN onm.job_run.dedupe_key IS 'At most one queued or running run per key, so the same job or target never runs twice at once.';
COMMENT ON COLUMN onm.job_run.cancel_requested_at IS 'Set by a cancel request; the worker stops within 5 seconds of seeing it (SEC-033).';
COMMENT ON COLUMN onm.job_run.updated_at IS 'Maintained by the repository.';

-- Retention: the maintenance role deletes finished runs (ADR-018).
GRANT DELETE ON onm.job_run TO onm_maint;

-- +migrate Down

-- Dev/test only.
DROP TABLE onm.job_run;
DROP TABLE onm.job;
