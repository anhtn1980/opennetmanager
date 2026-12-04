-- Change history (SPEC-001 §3.5, §4.16). Parent only: the partition manager
-- creates the monthly partitions and drops those older than 13 months.
--
-- Depends on 0001 only. In particular site_id has no foreign key: §4.16 lists
-- none, and table site belongs to migration 0002.

-- +migrate Up

CREATE TABLE onm.change_record (
  id           uuid NOT NULL,
  changed_at   timestamptz NOT NULL,
  site_id      uuid NOT NULL,
  entity_type  text NOT NULL,
  entity_id    uuid NOT NULL,
  op           text NOT NULL,
  changes      jsonb NOT NULL,
  cause_type   text NOT NULL,
  cause_id     uuid,
  job_run_id   uuid,
  collector_id uuid,
  PRIMARY KEY (id, changed_at),
  CONSTRAINT ck_change_record__op CHECK (op IN ('create', 'update', 'delete', 'restore', 'absent',
    'merge', 'split', 'replace', 'relocate', 'promote', 'demote', 'undo')),
  CONSTRAINT ck_change_record__cause_type CHECK (cause_type IN ('observation', 'user', 'reconciler', 'system', 'retention'))
) PARTITION BY RANGE (changed_at);

CREATE INDEX ix_change_record__entity ON onm.change_record (entity_type, entity_id, changed_at DESC);
CREATE INDEX ix_change_record__site_time ON onm.change_record (site_id, changed_at DESC);

COMMENT ON TABLE onm.change_record IS 'Field-level history of inventory, identity and topology entities (SPEC-001 §4.16). Partitioned monthly, kept 13 months. Owner module: history.';
COMMENT ON COLUMN onm.change_record.changed_at IS 'Time of the change; the partition key.';
COMMENT ON COLUMN onm.change_record.site_id IS 'Site of the changed entity.';
COMMENT ON COLUMN onm.change_record.entity_type IS 'Kind of entity, for example device or interface.';
COMMENT ON COLUMN onm.change_record.entity_id IS 'Soft reference: history outlives the entity.';
COMMENT ON COLUMN onm.change_record.changes IS 'Field-level diff {"field": [old, new]}; values under secret-looking names are redacted by the writer. Values are untrusted text.';
COMMENT ON COLUMN onm.change_record.cause_id IS 'Observation id, user id or identity operation id, according to cause_type.';
COMMENT ON COLUMN onm.change_record.job_run_id IS 'Job run that led to the change; soft reference.';
COMMENT ON COLUMN onm.change_record.collector_id IS 'Collector that observed the change; soft reference.';

-- History is written once: of the default privileges of 0001, onm_app keeps
-- SELECT and INSERT. Partitions give it nothing of their own.
REVOKE UPDATE, DELETE ON onm.change_record FROM onm_app;

-- The partition manager works as onm_maint and must own the parent (ADR-018).
ALTER TABLE onm.change_record OWNER TO onm_maint;

-- +migrate Down

DROP TABLE onm.change_record;
