#!/bin/sh
# Generates the secrets of the Compose deployment into secrets/ (CARD-M1-46;
# SPEC-004 SEC-013, SEC-075). Run once, as root (sudo), from any directory.
#
# Each file is mode 0400 and belongs to the user of the container that reads
# it: the server (uid 65532) for the DSNs and the vault master key, PostgreSQL
# (uid 999) for the role passwords. The server refuses a master key file that
# belongs to anyone else. Existing secrets are never overwritten: losing the
# master key makes every stored credential unreadable.
#
# Environment: ONM_SERVER_UID (65532), ONM_POSTGRES_UID (999), ONM_DB_NAME (onm),
# ONM_DB_HOST (postgres).
set -eu

dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)/secrets
server_uid=${ONM_SERVER_UID:-65532}
postgres_uid=${ONM_POSTGRES_UID:-999}
db=${ONM_DB_NAME:-onm}
host=${ONM_DB_HOST:-postgres}

server_files="db_owner_dsn db_app_dsn db_maint_dsn master_key"
postgres_files="postgres_password db_owner_password db_app_password db_maint_password"

fail() { echo "bootstrap-secrets: $*" >&2; exit 1; }

command -v openssl >/dev/null 2>&1 || fail "openssl is required"
[ "$(id -u)" = 0 ] || fail "run as root (sudo): the files must belong to the container users"

mkdir -p "$dir"
chmod 0700 "$dir"
for f in $server_files $postgres_files; do
	[ ! -e "$dir/$f" ] || fail "$dir/$f exists; refusing to overwrite any secret (delete secrets/ deliberately to start over)"
done

umask 077
# 32 random bytes as hex: no character needs quoting in a DSN or in SQL.
random() { openssl rand -hex 32; }

# write NAME UID: content on stdin, mode 0400, owned by UID.
write() {
	tmp="$dir/.$1.tmp"
	cat > "$tmp"
	chown "$2:$2" "$tmp"
	chmod 0400 "$tmp"
	mv "$tmp" "$dir/$1"
}

random | write postgres_password "$postgres_uid"
random | write master_key "$server_uid"
for role in owner app maint; do
	pw=$(random)
	printf '%s\n' "$pw" | write "db_${role}_password" "$postgres_uid"
	printf 'postgres://onm_%s:%s@%s:5432/%s?sslmode=disable\n' "$role" "$pw" "$host" "$db" | write "db_${role}_dsn" "$server_uid"
done
unset pw

echo "bootstrap-secrets: wrote 8 files to $dir"
echo "bootstrap-secrets: back up secrets/master_key; without it stored credentials cannot be decrypted"
