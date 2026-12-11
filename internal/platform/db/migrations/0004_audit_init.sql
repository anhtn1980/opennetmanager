-- Audit chain (SPEC-001 §4.3, SEC-040–042). Monthly partitions are
-- created by the partition manager using the maintenance pool.

-- +migrate Up

CREATE SEQUENCE onm.audit_record_seq AS bigint;

CREATE TABLE onm.audit_record (
  id             uuid NOT NULL,
  occurred_at    timestamptz NOT NULL,
  actor_type     text NOT NULL,
  actor_id       uuid,
  actor_name     text,
  action         text NOT NULL,
  target_type    text,
  target_id      uuid,
  site_id        uuid,
  outcome        text NOT NULL,
  correlation_id text,
  client_ip      inet,
  details        jsonb NOT NULL,
  seq            bigint NOT NULL,
  prev_hash      bytea,
  hash           bytea NOT NULL,
  PRIMARY KEY (id, occurred_at),
  CONSTRAINT ck_audit_record__actor_type CHECK (actor_type IN ('user', 'api_token', 'system', 'collector', 'plugin')),
  CONSTRAINT ck_audit_record__outcome CHECK (outcome IN ('success', 'denied', 'error')),
  CONSTRAINT ck_audit_record__prev_hash CHECK (prev_hash IS NOT NULL OR action = 'audit.genesis')
) PARTITION BY RANGE (occurred_at);

CREATE UNIQUE INDEX ux_audit_record__seq ON onm.audit_record (seq, occurred_at);
CREATE INDEX ix_audit_record__occurred_at ON onm.audit_record USING brin (occurred_at);
CREATE INDEX ix_audit_record__target ON onm.audit_record (target_type, target_id, occurred_at DESC);
CREATE INDEX ix_audit_record__actor ON onm.audit_record (actor_id, occurred_at DESC);
CREATE INDEX ix_audit_record__action ON onm.audit_record (action, occurred_at DESC);

COMMENT ON TABLE onm.audit_record IS 'Append-only audit chain. Monthly partitions are managed by onm_maint.';

REVOKE UPDATE, DELETE, TRUNCATE ON onm.audit_record FROM onm_app;
GRANT USAGE ON SEQUENCE onm.audit_record_seq TO onm_maint;
ALTER TABLE onm.audit_record OWNER TO onm_maint;

-- +migrate Down

DROP TABLE onm.audit_record;
DROP SEQUENCE onm.audit_record_seq;
