#!/bin/sh
# PostgreSQL init script (docker-entrypoint-initdb.d), run once by the image
# entrypoint as the postgres user when the data volume is initialised
# (CARD-M1-46; SPEC-001 §4.18; ADR-018; OQ-M1-08).
#
# Creates the four onm_* roles (migration 0001 creates them too when missing, so
# this is safe either way), gives onm_owner/onm_app/onm_maint LOGIN and the
# passwords from the Docker secrets, makes onm_owner a member of onm_maint and
# makes onm_owner the owner of the database, which the migrations need to revoke
# TEMPORARY from PUBLIC (ADR-018).
set -eu

secret() {
	v=$(cat "/run/secrets/$1")
	case $v in
		*[!0-9a-f]*|'') echo "10-onm-roles: /run/secrets/$1 is not lower-case hex" >&2; exit 1 ;;
	esac
	printf '%s' "$v"
}

# The passwords go to psql on standard input, never on its command line.
{
	printf '\\set ON_ERROR_STOP on\n'
	printf "\\\\set owner_pw '%s'\n" "$(secret db_owner_password)"
	printf "\\\\set app_pw '%s'\n" "$(secret db_app_password)"
	printf "\\\\set maint_pw '%s'\n" "$(secret db_maint_password)"
	cat <<'SQL'
DO $$
DECLARE
  r text;
BEGIN
  FOREACH r IN ARRAY ARRAY['onm_owner', 'onm_app', 'onm_maint', 'onm_readonly'] LOOP
    IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = r) THEN
      EXECUTE format('CREATE ROLE %I NOLOGIN', r);
    END IF;
  END LOOP;
END
$$;
ALTER ROLE onm_owner WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'owner_pw';
ALTER ROLE onm_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'app_pw';
ALTER ROLE onm_maint WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD :'maint_pw';
GRANT onm_maint TO onm_owner;
SELECT format('ALTER DATABASE %I OWNER TO onm_owner', current_database()) \gexec
SQL
} | psql -v ON_ERROR_STOP=1 -q --no-psqlrc --username "$POSTGRES_USER" --dbname "$POSTGRES_DB"

echo "10-onm-roles: roles onm_owner, onm_app, onm_maint can log in; onm_owner owns $POSTGRES_DB"
