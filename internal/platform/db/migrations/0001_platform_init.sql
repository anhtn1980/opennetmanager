-- Platform initialisation: roles, extensions, schema onm, default privileges,
-- onm.uuid_v7() and the setting table (SPEC-001 §3.2, §4.1, §4.18; SEC-075).
--
-- This file must work in two situations:
--   1. run by a superuser on a cluster without the onm_* roles (dev, tests);
--   2. run by onm_owner (not a superuser) after deployment has already created
--      the four roles, granted onm_maint to onm_owner and granted onm_owner
--      CREATE on the database (Compose, CARD-M1-46).

-- +migrate Up

-- Roles are cluster-wide and created without login; deployment sets login and
-- passwords (OQ-M1-08). onm_owner is made a member of onm_maint so that a later
-- migration can hand a partitioned parent to onm_maint and still alter it.
DO $$
DECLARE
  r text;
BEGIN
  FOREACH r IN ARRAY ARRAY['onm_owner', 'onm_app', 'onm_maint', 'onm_readonly'] LOOP
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = r) THEN
      BEGIN
        EXECUTE format('CREATE ROLE %I NOLOGIN', r);
      EXCEPTION WHEN duplicate_object OR unique_violation THEN
        NULL; -- created meanwhile by a migration of another database
      END;
    END IF;
  END LOOP;

  IF NOT pg_has_role('onm_owner', 'onm_maint', 'MEMBER') THEN
    GRANT onm_maint TO onm_owner;
  END IF;

  IF NOT has_database_privilege('onm_owner', current_database(), 'CREATE') THEN
    EXECUTE format('GRANT CREATE ON DATABASE %I TO onm_owner', current_database());
  END IF;

  -- Temporary tables are searched before schema onm, so only onm_owner keeps
  -- the right to create them. Like the REVOKE on public below, this needs the
  -- owner of the database (or a superuser); for anyone else it only warns.
  EXECUTE format('REVOKE TEMPORARY ON DATABASE %I FROM PUBLIC', current_database());
  EXECUTE format('GRANT TEMPORARY ON DATABASE %I TO onm_owner', current_database());
END
$$;

CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;

-- The runner has already created the schema and its ledger; hand both over.
CREATE SCHEMA IF NOT EXISTS onm;
ALTER SCHEMA onm OWNER TO onm_owner;
ALTER TABLE onm.schema_migration OWNER TO onm_owner;

-- A database upgraded from PostgreSQL 14 or earlier may still let every role
-- create objects in public. This needs the owner of that schema; for anyone
-- else it only warns, and the application pool then refuses to start.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;

-- Everything below is created by, and therefore owned by, onm_owner.
SET LOCAL ROLE onm_owner;

REVOKE ALL ON SCHEMA onm FROM PUBLIC;
GRANT USAGE ON SCHEMA onm TO onm_app, onm_maint, onm_readonly;
-- onm_maint creates partitions of the parents it owns (SPEC-001 §3.8).
GRANT CREATE ON SCHEMA onm TO onm_maint;

-- Future objects: onm_app gets DML and no DDL. A table that needs less (for
-- example audit_record, SEC-041) revokes in its own migration. onm_maint only
-- reads: a table with a retention period grants it DELETE in its own migration
-- (SPEC-001 §3.7).
ALTER DEFAULT PRIVILEGES FOR ROLE onm_owner IN SCHEMA onm
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO onm_app;
ALTER DEFAULT PRIVILEGES FOR ROLE onm_owner IN SCHEMA onm
  GRANT SELECT ON TABLES TO onm_maint;
ALTER DEFAULT PRIVILEGES FOR ROLE onm_owner IN SCHEMA onm
  GRANT SELECT ON TABLES TO onm_readonly;
ALTER DEFAULT PRIVILEGES FOR ROLE onm_owner IN SCHEMA onm
  GRANT USAGE, SELECT ON SEQUENCES TO onm_app;
ALTER DEFAULT PRIVILEGES FOR ROLE onm_owner IN SCHEMA onm
  GRANT SELECT ON SEQUENCES TO onm_readonly;
-- Partitions created by onm_maint stay readable directly, for example by a
-- dump taken as onm_readonly.
ALTER DEFAULT PRIVILEGES FOR ROLE onm_maint IN SCHEMA onm
  GRANT SELECT ON TABLES TO onm_readonly;
-- Functions are not executable by everyone. PUBLIC's built-in default can only
-- be revoked without IN SCHEMA.
ALTER DEFAULT PRIVILEGES FOR ROLE onm_owner
  REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE onm_owner IN SCHEMA onm
  GRANT EXECUTE ON FUNCTIONS TO onm_app, onm_maint;

-- The ledger predates the default privileges: everyone may read it, only the
-- owner writes it.
GRANT SELECT ON onm.schema_migration TO onm_app, onm_maint, onm_readonly;

-- UUID version 7 for seeds and tests; applications generate their own
-- (SPEC-001 §3.2). Layout (RFC 9562): 48 bits of Unix milliseconds, the
-- version, 12 bits of sub-millisecond fraction (method 3) so that values made
-- one after another sort in creation order, then the variant and random bits.
CREATE FUNCTION onm.uuid_v7() RETURNS uuid
LANGUAGE plpgsql VOLATILE PARALLEL SAFE
AS $$
DECLARE
  us  bigint := floor(extract(epoch FROM clock_timestamp()) * 1000000)::bigint;
  ms  bigint := us / 1000;
  sub int    := ((us % 1000) * 4096 / 1000)::int;
  b   bytea  := uuid_send(gen_random_uuid());
BEGIN
  b := overlay(b PLACING substring(int8send(ms) FROM 3) FROM 1 FOR 6);
  b := set_byte(b, 6, 112 + (sub >> 8));
  b := set_byte(b, 7, sub & 255);
  RETURN encode(b, 'hex')::uuid;
END
$$;
COMMENT ON FUNCTION onm.uuid_v7() IS 'UUID version 7 for seeds and tests; the application generates ids itself.';

CREATE TABLE onm.setting (
  key        text PRIMARY KEY,
  value      jsonb NOT NULL,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE onm.setting IS 'Server settings as key/value pairs (SPEC-001 §4.1). Owner module: platform.';
COMMENT ON COLUMN onm.setting.key IS 'Dotted setting name, e.g. retention.metrics.raw_days.';
COMMENT ON COLUMN onm.setting.value IS 'Validated against a schema in code.';
COMMENT ON COLUMN onm.setting.updated_by IS 'app_user who last changed the value; the foreign key is added with app_user (migration 0003).';

-- +migrate Down

-- Dev/test only. Roles, extensions, the schema and the ledger stay.
DROP TABLE onm.setting;
DROP FUNCTION onm.uuid_v7();
