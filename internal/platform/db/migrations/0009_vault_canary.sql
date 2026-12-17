-- Key-check entry of the vault (OQ-M1-09, ADR-017). The server writes one
-- system_canary entry with a known plaintext at first start, so that
-- onm-server vault verify can check the master key against stored data even
-- before any other secret exists.

-- +migrate Up

ALTER TABLE onm.vault_entry DROP CONSTRAINT ck_vault_entry__purpose;
ALTER TABLE onm.vault_entry ADD CONSTRAINT ck_vault_entry__purpose CHECK (purpose IN ('device_credential',
  'notification_secret', 'mfa_totp', 'config_unredacted_key', 'plugin_secret', 'system_canary'));

-- +migrate Down

-- Dev/test only.
DELETE FROM onm.vault_entry WHERE purpose = 'system_canary';
ALTER TABLE onm.vault_entry DROP CONSTRAINT ck_vault_entry__purpose;
ALTER TABLE onm.vault_entry ADD CONSTRAINT ck_vault_entry__purpose CHECK (purpose IN ('device_credential',
  'notification_secret', 'mfa_totp', 'config_unredacted_key', 'plugin_secret'));
