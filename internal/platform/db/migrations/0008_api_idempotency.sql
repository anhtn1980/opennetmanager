-- Stored responses for the Idempotency-Key header (SPEC-001 §4.1, SPEC-005
-- D13). A row with status 0 marks a request still in flight; the middleware
-- writes the final status and body when the handler returns, or deletes the
-- row when there is nothing to replay. Grants come from the default privileges
-- of 0001; retention adds DELETE for onm_maint (ADR-018).

-- +migrate Up

CREATE TABLE onm.api_idempotency (
  principal_key text NOT NULL CONSTRAINT ck_api_idempotency__principal_key CHECK (principal_key ~ '^(user|token):[0-9a-f-]{36}$'),
  key           text NOT NULL CONSTRAINT ck_api_idempotency__key CHECK (char_length(key) BETWEEN 1 AND 128),
  request_hash  bytea NOT NULL CONSTRAINT ck_api_idempotency__request_hash CHECK (octet_length(request_hash) = 32),
  status        smallint NOT NULL CONSTRAINT ck_api_idempotency__status CHECK (status = 0 OR status BETWEEN 200 AND 599),
  response      jsonb,
  created_at    timestamptz NOT NULL DEFAULT now(),
  expires_at    timestamptz NOT NULL DEFAULT now() + interval '24 hours',
  PRIMARY KEY (principal_key, key)
);
CREATE INDEX ix_api_idempotency__expires_at ON onm.api_idempotency (expires_at);

COMMENT ON TABLE onm.api_idempotency IS 'Stored first responses per principal and Idempotency-Key, replayed for 24 h (SPEC-005 D13). Owner module: platform.';
COMMENT ON COLUMN onm.api_idempotency.principal_key IS 'user:<id> or token:<id>.';
COMMENT ON COLUMN onm.api_idempotency.key IS 'Client-supplied key, at most 128 characters. Untrusted text.';
COMMENT ON COLUMN onm.api_idempotency.request_hash IS 'SHA-256 of method, path and canonical body; a different hash for the same key is refused with 422.';
COMMENT ON COLUMN onm.api_idempotency.status IS 'Stored HTTP status; 0 while the first request is still in flight.';
COMMENT ON COLUMN onm.api_idempotency.response IS 'Stored response body after redaction; never contains secrets (SEC-023).';
COMMENT ON COLUMN onm.api_idempotency.expires_at IS 'End of the replay window; the row is deleted after it (SPEC-001 §3.7).';

-- Retention: the maintenance role deletes expired rows (ADR-018).
GRANT DELETE ON onm.api_idempotency TO onm_maint;

-- +migrate Down

DROP TABLE onm.api_idempotency;
