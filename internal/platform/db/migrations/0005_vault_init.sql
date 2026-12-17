-- Credential vault (SPEC-001 §4.4, SPEC-004 SEC-012…014, ADR-008). A secret is
-- encrypted with its own random data-encryption key (DEK); the DEK is wrapped
-- with a key-encryption key (KEK) derived from the master key, which is held
-- outside the database. Grants come from the default privileges of 0001.

-- +migrate Up

CREATE TABLE onm.vault_entry (
  id           uuid PRIMARY KEY,
  purpose      text NOT NULL CONSTRAINT ck_vault_entry__purpose CHECK (purpose IN ('device_credential',
    'notification_secret', 'mfa_totp', 'config_unredacted_key', 'plugin_secret')),
  provider     text NOT NULL CONSTRAINT ck_vault_entry__provider CHECK (provider IN ('local', 'external')),
  algorithm    text NOT NULL,
  kek_id       text NOT NULL,
  wrapped_dek  bytea,
  nonce        bytea,
  ciphertext   bytea,
  external_ref text,
  version      integer NOT NULL DEFAULT 1 CONSTRAINT ck_vault_entry__version CHECK (version >= 1),
  rotated_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT ck_vault_entry__material CHECK (
    (provider = 'local' AND ciphertext IS NOT NULL AND wrapped_dek IS NOT NULL AND nonce IS NOT NULL)
    OR (provider = 'external' AND external_ref IS NOT NULL))
);
CREATE INDEX ix_vault_entry__kek_id ON onm.vault_entry (kek_id);
COMMENT ON TABLE onm.vault_entry IS 'Envelope-encrypted secrets (SPEC-001 §4.4, SEC-012). Secrets never leave the vault module in plaintext except to the call that uses them, and never through the API. Owner module: vault.';
COMMENT ON COLUMN onm.vault_entry.provider IS 'local: encrypted here; external: reserved for a future key management service.';
COMMENT ON COLUMN onm.vault_entry.algorithm IS 'AEAD used for the secret and for wrapping its key, for example aes-256-gcm.';
COMMENT ON COLUMN onm.vault_entry.kek_id IS 'Identifier of the key-encryption key that wraps the DEK; a re-wrap after master-key rotation changes it without touching the ciphertext.';
COMMENT ON COLUMN onm.vault_entry.wrapped_dek IS 'Nonce and data-encryption key encrypted with the KEK; bound to the entry id.';
COMMENT ON COLUMN onm.vault_entry.nonce IS 'Nonce of the secret ciphertext.';
COMMENT ON COLUMN onm.vault_entry.ciphertext IS 'Secret material encrypted with the DEK; associated data is id, purpose and version, so a ciphertext cannot be moved between rows.';
COMMENT ON COLUMN onm.vault_entry.external_ref IS 'Reference for provider external.';
COMMENT ON COLUMN onm.vault_entry.version IS 'Increments when the secret is replaced.';
COMMENT ON COLUMN onm.vault_entry.updated_at IS 'Maintained by the repository.';

-- The read-only role sees the metadata only, not the key material (ADR-018).
REVOKE SELECT ON onm.vault_entry FROM onm_readonly;
GRANT SELECT (id, purpose, provider, algorithm, kek_id, external_ref, version, rotated_at, created_at, updated_at)
  ON onm.vault_entry TO onm_readonly;

-- app_user.mfa_vault_entry_id (migration 0003) refers to the TOTP secret (M3).
ALTER TABLE onm.app_user ADD CONSTRAINT fk_app_user__mfa_vault_entry_id
  FOREIGN KEY (mfa_vault_entry_id) REFERENCES onm.vault_entry (id) ON DELETE RESTRICT;

-- +migrate Down

-- Dev/test only.
ALTER TABLE onm.app_user DROP CONSTRAINT fk_app_user__mfa_vault_entry_id;
DROP TABLE onm.vault_entry;
