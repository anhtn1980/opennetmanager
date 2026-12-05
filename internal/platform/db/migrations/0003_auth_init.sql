-- Identity and access: users, roles (seeded), role assignments, external
-- identities, server-side sessions and API tokens (SPEC-001 §4.3, SEC-002,
-- SEC-004, SEC-006). Also adds the foreign key that setting.updated_by has been
-- waiting for since 0001. app_user.mfa_vault_entry_id gets its key with
-- vault_entry (0005).
--
-- Depends on 0001 and 0002 (user_role.site_id). Grants come from the default
-- privileges of 0001 unless changed below.

-- +migrate Up

CREATE TABLE onm.app_user (
  id                  uuid PRIMARY KEY,
  username            public.citext NOT NULL,
  display_name        text NOT NULL,
  email               public.citext,
  password_hash       text,
  mfa_vault_entry_id  uuid,
  status              text NOT NULL CONSTRAINT ck_app_user__status CHECK (status IN ('active', 'locked', 'disabled')),
  locale              text NOT NULL DEFAULT 'en' CONSTRAINT ck_app_user__locale CHECK (locale IN ('en', 'vi')),
  failed_logins       smallint NOT NULL DEFAULT 0,
  last_login_at       timestamptz,
  password_changed_at timestamptz,
  deleted_at          timestamptz,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_app_user__username ON onm.app_user (username) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX ux_app_user__email ON onm.app_user (email) WHERE deleted_at IS NULL AND email IS NOT NULL;
COMMENT ON TABLE onm.app_user IS 'Users (SPEC-001 §4.3). Owner module: auth.';
COMMENT ON COLUMN onm.app_user.username IS 'Case-insensitive, unique among users that are not deleted.';
COMMENT ON COLUMN onm.app_user.password_hash IS 'Argon2id PHC string (SEC-002); NULL for users without a local password. Not readable by onm_readonly.';
COMMENT ON COLUMN onm.app_user.mfa_vault_entry_id IS 'TOTP secret in the vault (M3); the foreign key is added with vault_entry (migration 0005).';
COMMENT ON COLUMN onm.app_user.failed_logins IS 'Consecutive failed logins, input of login throttling (SEC-003).';
COMMENT ON COLUMN onm.app_user.deleted_at IS 'Soft delete.';
COMMENT ON COLUMN onm.app_user.updated_at IS 'Maintained by the repository; strictly increasing per row, so it serves as the row version. Login bookkeeping does not change it.';

CREATE TABLE onm.role (
  key         text PRIMARY KEY,
  description text NOT NULL,
  permissions text[] NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE onm.role IS 'Seeded roles (SPEC-001 §4.3, ADR-008); not editable at run time. Owner module: auth.';
COMMENT ON COLUMN onm.role.permissions IS 'Permission keys of SPEC-005 §3.3. The catalogue lives in code; this column is informational and checked by tests.';
-- Roles change only through migrations.
REVOKE INSERT, UPDATE, DELETE ON onm.role FROM onm_app;

CREATE TABLE onm.user_role (
  user_id    uuid NOT NULL CONSTRAINT fk_user_role__user_id REFERENCES onm.app_user (id) ON DELETE CASCADE,
  role_key   text NOT NULL CONSTRAINT fk_user_role__role_key REFERENCES onm.role (key) ON DELETE RESTRICT,
  site_id    uuid CONSTRAINT fk_user_role__site_id REFERENCES onm.site (id) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_user_role
  ON onm.user_role (user_id, role_key, coalesce(site_id, '00000000-0000-0000-0000-000000000000'::uuid));
COMMENT ON TABLE onm.user_role IS 'Role assignments (SPEC-001 §4.3). Owner module: auth.';
COMMENT ON COLUMN onm.user_role.site_id IS 'NULL means all sites. Per-site scoping is enforced from M5.';

CREATE TABLE onm.auth_identity (
  id            uuid PRIMARY KEY,
  user_id       uuid NOT NULL CONSTRAINT fk_auth_identity__user_id REFERENCES onm.app_user (id) ON DELETE RESTRICT,
  provider      text NOT NULL,
  subject       text NOT NULL,
  last_login_at timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_auth_identity__provider_subject ON onm.auth_identity (provider, subject);
COMMENT ON TABLE onm.auth_identity IS 'External (OIDC) identities of users (SPEC-001 §4.3); unused until M4. Owner module: auth.';
COMMENT ON COLUMN onm.auth_identity.subject IS 'Subject identifier at the provider.';

CREATE TABLE onm.user_session (
  id_hash      bytea PRIMARY KEY CONSTRAINT ck_user_session__id_hash CHECK (octet_length(id_hash) = 32),
  user_id      uuid NOT NULL CONSTRAINT fk_user_session__user_id REFERENCES onm.app_user (id) ON DELETE CASCADE,
  created_at   timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL,
  expires_at   timestamptz NOT NULL,
  client_ip    inet,
  user_agent   text CONSTRAINT ck_user_session__user_agent CHECK (char_length(user_agent) <= 400),
  mfa_passed   boolean NOT NULL DEFAULT false,
  step_up_at   timestamptz,
  updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ix_user_session__user_id ON onm.user_session (user_id);
CREATE INDEX ix_user_session__expires_at ON onm.user_session (expires_at);
COMMENT ON TABLE onm.user_session IS 'Server-side sessions behind HTTP-only cookies (SPEC-001 §4.3, SEC-004). Owner module: auth.';
COMMENT ON COLUMN onm.user_session.id_hash IS 'SHA-256 of the cookie value; the value itself is never stored. Not readable by onm_readonly.';
COMMENT ON COLUMN onm.user_session.expires_at IS 'Absolute end of the session; expired rows are deleted 7 days later (SPEC-001 §3.7).';
COMMENT ON COLUMN onm.user_session.user_agent IS 'Untrusted text, cut to 400 characters by the repository.';
COMMENT ON COLUMN onm.user_session.step_up_at IS 'Last successful re-authentication (SEC-011).';
-- Retention: the maintenance role deletes expired sessions (ADR-018).
GRANT DELETE ON onm.user_session TO onm_maint;

CREATE TABLE onm.api_token (
  id           uuid PRIMARY KEY,
  user_id      uuid NOT NULL CONSTRAINT fk_api_token__user_id REFERENCES onm.app_user (id) ON DELETE RESTRICT,
  name         text NOT NULL,
  prefix       text NOT NULL CONSTRAINT ck_api_token__prefix CHECK (char_length(prefix) = 8),
  token_hash   bytea NOT NULL CONSTRAINT ck_api_token__token_hash CHECK (octet_length(token_hash) = 32),
  scopes       text[] NOT NULL,
  expires_at   timestamptz,
  last_used_at timestamptz,
  last_used_ip inet,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_api_token__user_name ON onm.api_token (user_id, name) WHERE revoked_at IS NULL;
CREATE UNIQUE INDEX ux_api_token__prefix ON onm.api_token (prefix);
CREATE UNIQUE INDEX ux_api_token__token_hash ON onm.api_token (token_hash);
COMMENT ON TABLE onm.api_token IS 'Scoped API tokens (SPEC-001 §4.3, SEC-006). Owner module: auth.';
COMMENT ON COLUMN onm.api_token.prefix IS 'First 8 characters of the token, shown in the UI.';
COMMENT ON COLUMN onm.api_token.token_hash IS 'SHA-256 of the full token; the token itself is never stored. Not readable by onm_readonly.';
COMMENT ON COLUMN onm.api_token.scopes IS 'Subset of the permissions of the user.';
COMMENT ON COLUMN onm.api_token.expires_at IS 'The repository requires it and treats a token without it as unusable (SEC-006).';
COMMENT ON COLUMN onm.api_token.last_used_at IS 'Updated at most once per minute, together with last_used_ip.';

-- onm_readonly must not read password, session or token hashes (ADR-018). A
-- column-level grant also keeps columns added later closed until granted. A
-- dump of these tables therefore needs a role other than onm_readonly.
REVOKE SELECT ON onm.app_user, onm.user_session, onm.api_token FROM onm_readonly;
GRANT SELECT (id, username, display_name, email, mfa_vault_entry_id, status, locale, failed_logins,
  last_login_at, password_changed_at, deleted_at, created_at, updated_at) ON onm.app_user TO onm_readonly;
GRANT SELECT (user_id, created_at, last_seen_at, expires_at, client_ip, user_agent, mfa_passed,
  step_up_at, updated_at) ON onm.user_session TO onm_readonly;
GRANT SELECT (id, user_id, name, prefix, scopes, expires_at, last_used_at, last_used_ip, revoked_at,
  created_at, updated_at) ON onm.api_token TO onm_readonly;

ALTER TABLE onm.setting
  ADD CONSTRAINT fk_setting__updated_by FOREIGN KEY (updated_by) REFERENCES onm.app_user (id) ON DELETE RESTRICT;

-- Roles of SPEC-005 §3.3 (ADR-016 OQ-13). "public" is not a role permission,
-- and viewers get "export" only through the auth.viewer_export setting.
INSERT INTO onm.role (key, description, permissions)
VALUES
  ('viewer', 'Read inventory, topology, history and job status.', ARRAY[
    'self', 'stream.subscribe', 'site.read', 'job.read', 'inventory.read', 'endpoints.read', 'topology.read',
    'history.read', 'identity.read']),
  ('operator', 'Everything a viewer may, plus operating discovery, editing inventory and exporting.', ARRAY[
    'self', 'stream.subscribe', 'site.read', 'job.read', 'inventory.read', 'endpoints.read', 'topology.read',
    'history.read', 'identity.read',
    'settings.read', 'job.cancel', 'discovery.read', 'discovery.run', 'inventory.edit', 'endpoints.edit',
    'identity.review', 'export']),
  ('admin', 'Full administration of the server.', ARRAY[
    'self', 'stream.subscribe', 'site.read', 'job.read', 'inventory.read', 'endpoints.read', 'topology.read',
    'history.read', 'identity.read',
    'settings.read', 'job.cancel', 'discovery.read', 'discovery.run', 'inventory.edit', 'endpoints.edit',
    'identity.review', 'export',
    'site.manage', 'user.manage', 'token.manage', 'settings.manage', 'audit.read', 'discovery.manage',
    'credential.read', 'credential.manage', 'inventory.delete', 'identity.admin'])
ON CONFLICT DO NOTHING;

-- +migrate Down

-- Dev/test only.
ALTER TABLE onm.setting DROP CONSTRAINT fk_setting__updated_by;
DROP TABLE onm.api_token;
DROP TABLE onm.user_session;
DROP TABLE onm.auth_identity;
DROP TABLE onm.user_role;
DROP TABLE onm.role;
DROP TABLE onm.app_user;
