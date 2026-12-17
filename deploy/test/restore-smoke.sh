#!/bin/sh
# Restore smoke test (CARD-M1-47; SPEC-004 SEC-014, SEC-066; SPEC-001 §5).
#
# Runs the backup and restore procedure of docs/runbooks/BACKUP_RESTORE.md
# against a throw-away copy of the Compose deployment (deploy/compose):
#
#   1. starts a stack, completes first-run setup, creates a user, and checks
#      that the vault (the key-check entry the server writes at its first
#      start) and the audit hash chain verify;
#   2. backs up: pg_dump custom format, encrypted with a passphrase that is not
#      the master key, and the master key copied to a separate directory, every
#      file mode 0600;
#   3. removes the stack and its volumes, prepares a new one as on a new host
#      (new secrets, then the master key from its backup), restores the dump;
#   4. checks that "vault verify" and "audit verify" pass, that the user and
#      the audit records came back and that the administrator can log in;
#   5. checks that "vault verify" fails when it is given another master key.
#
# Each runbook command is run here as written there, with $compose, $backup_dir
# and $key_dir pointing at this test's own stack and directories. Nothing
# outside its temporary directory and its Compose projects is touched.
#
# Needs: docker with Compose v2, the image built by "make image" (onm-server:dev),
# openssl, gpg, curl, jq, and sudo when not run as root (the secrets belong to
# the container users).
#
# Environment: ONM_IMAGE (onm-server:dev), ONM_SMOKE_HTTPS_PORT (18443),
# ONM_SMOKE_HTTP_PORT (18080), ONM_SMOKE_KEEP=1 keeps the stack and the
# temporary directory for inspection.
set -eu

repo=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
export ONM_IMAGE="${ONM_IMAGE:-onm-server:dev}"
export ONM_HTTPS_PORT="${ONM_SMOKE_HTTPS_PORT:-18443}"
export ONM_HTTP_PORT="${ONM_SMOKE_HTTP_PORT:-18080}"
export ONM_PUBLISH_ADDRESS=127.0.0.1
if [ "$(id -u)" = 0 ]; then sudo=; else sudo=sudo; fi

for tool in docker openssl gpg curl jq; do
	command -v "$tool" >/dev/null 2>&1 || { echo "restore-smoke: $tool is required" >&2; exit 2; }
done
docker image inspect "$ONM_IMAGE" >/dev/null 2>&1 || {
	echo "restore-smoke: image $ONM_IMAGE not found; run \"make image\" first" >&2
	exit 2
}

work=$(mktemp -d "${TMPDIR:-/tmp}/onm-restore-smoke.XXXXXX")
chmod 0700 "$work"
jar=$work/cookies
step=0
current=

section() { step=$((step + 1)); echo; echo "== $step. $*"; }
pass() { echo "ok:   $*"; }
fail() {
	echo "FAIL: $*"
	if [ -n "$current" ]; then
		$current ps || true
		$current logs --no-color --tail 200 || true
	fi
	exit 1
}
# run CMD...: prints the command, as the runbook has it, then runs it.
run() { echo "+ $*"; "$@"; }

# stack NAME: a copy of deploy/compose as its own Compose project. Prints the
# compose command for it.
stack() {
	dir=$work/$1
	mkdir -p "$dir/initdb"
	cp "$repo/deploy/compose/compose.yaml" "$repo/deploy/compose/bootstrap-secrets.sh" "$dir/"
	cp "$repo/deploy/compose/initdb/10-onm-roles.sh" "$dir/initdb/"
	mkdir -p "$dir/secrets"
	cp "$repo/deploy/compose/secrets/.gitignore" "$dir/secrets/"
	# Readable by the container users whatever the umask was (the backup
	# step sets 077).
	chmod 0755 "$dir" "$dir/initdb" "$dir/initdb/10-onm-roles.sh" "$dir/bootstrap-secrets.sh"
	chmod 0644 "$dir/compose.yaml"
	echo "docker compose -p onm-restore-smoke-$1 -f $dir/compose.yaml"
}

cleanup() {
	status=$?
	if [ "${ONM_SMOKE_KEEP:-}" = 1 ]; then
		echo "restore-smoke: kept $work and the onm-restore-smoke-* Compose projects"
		exit "$status"
	fi
	for name in original restored; do
		[ -f "$work/$name/compose.yaml" ] || continue
		docker compose -p "onm-restore-smoke-$name" -f "$work/$name/compose.yaml" \
			down --volumes --remove-orphans >/dev/null 2>&1 || true
	done
	$sudo rm -rf "$work"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

base=https://127.0.0.1:$ONM_HTTPS_PORT
# api METHOD PATH [JSON]: one API call with the browser headers the CSRF check
# wants; the body goes to $work/body and the status to $code.
api() {
	if [ -n "${3-}" ]; then printf '%s' "$3" > "$work/request"; else : > "$work/request"; fi
	code=$(curl -sk --max-time 15 -o "$work/body" -w '%{http_code}' -X "$1" \
		-b "$jar" -c "$jar" \
		-H 'X-ONM-Request: 1' -H 'Sec-Fetch-Site: same-origin' -H "Origin: $base" \
		-H 'Content-Type: application/json' -H "Idempotency-Key: $(openssl rand -hex 16)" \
		--data-binary "@$work/request" "$base$2") || code=000
}
expect_code() { # what want
	[ "$code" = "$2" ] || fail "$1: HTTP $code, want $2: $(head -c 300 "$work/body")"
	pass "$1: HTTP $code"
}
wait_ready() {
	i=0
	until [ "$(curl -sk -o /dev/null -w '%{http_code}' --max-time 5 "$base/ready" || true)" = 200 ]; do
		i=$((i + 1))
		[ "$i" -le 90 ] || fail "the server was not ready after 90 s"
		sleep 1
	done
	pass "/ready answers 200"
}
vault_verify() { # when
	if ! $compose exec -T onm-server /onm-server vault verify > "$work/verify.out" 2>&1; then
		cat "$work/verify.out"
		fail "vault verify failed $1"
	fi
	cat "$work/verify.out"
	grep -q '; failed 0;' "$work/verify.out" || fail "vault verify reported failures $1"
	pass "vault verify $1"
}
psql_count() { # SQL -> one number
	$compose exec -T postgres psql -U postgres -d onm -Atqc "$1"
}
counts() {
	echo "users=$(psql_count 'SELECT count(*) FROM onm.app_user')" \
		"audit=$(psql_count 'SELECT count(*) FROM onm.audit_record')" \
		"vault=$(psql_count 'SELECT count(*) FROM onm.vault_entry')"
}

admin_name=smoke-admin
user_name=smoke-operator
# Generated for this run only and never printed.
admin_pw=$(openssl rand -hex 16)
user_pw=$(openssl rand -hex 16)

# --- 1. the original deployment -------------------------------------------
section "original deployment with synthetic data"
compose=$(stack original)
current=$compose
$sudo sh "$work/original/bootstrap-secrets.sh" >/dev/null
run $compose up -d --wait postgres
run $compose up -d onm-server
wait_ready

token=$($compose logs --no-color onm-server 2>&1 | sed -n 's/.*Setup token: \([A-Za-z0-9_-]*\).*/\1/p' | tail -n 1)
[ -n "$token" ] || fail "no setup token in the server log"
api POST /api/v1/setup "$(jq -nc --arg t "$token" --arg u "$admin_name" --arg p "$admin_pw" \
	'{setup_token: $t, admin: {username: $u, display_name: "Smoke admin", password: $p}}')"
expect_code "first-run setup" 201
api POST /api/v1/auth/step-up "$(jq -nc --arg p "$admin_pw" '{password: $p}')"
expect_code "step-up" 200
api POST /api/v1/users "$(jq -nc --arg u "$user_name" --arg p "$user_pw" \
	'{username: $u, display_name: "Smoke operator", password: $p, roles: [{role: "operator", site_id: null}]}')"
expect_code "create a user" 201

echo "+ $compose exec -T onm-server /onm-server vault verify"
vault_verify "before the backup"
run $compose exec -T onm-server /onm-server audit verify || fail "audit verify failed before the backup"
echo "+ $compose exec -T postgres psql -U postgres -d onm -Atc \"SELECT kek_id, count(*) FROM onm.vault_entry GROUP BY kek_id\""
kek_before=$($compose exec -T postgres psql -U postgres -d onm -Atc "SELECT kek_id, count(*) FROM onm.vault_entry GROUP BY kek_id")
echo "$kek_before"
before=$(counts)
echo "rows before the backup: $before"
case $before in *vault=0) fail "no vault entry to check" ;; esac

# --- 2. backup -------------------------------------------------------------
section "backup (BACKUP_RESTORE.md, Back up)"
backup_dir=$work/backup
key_dir=$work/key-backup
passphrase_file=$work/backup-passphrase
# The passphrase stands for the operator's own, kept in a password manager.
(umask 077 && openssl rand -base64 32 > "$passphrase_file")
secrets=$work/original/secrets

# Runbook commands, as written there.
run umask 077
run mkdir -p "$backup_dir" "$key_dir"
# backup NAME: steps 3 and 4 of the runbook for one archive.
backup() {
	echo "+ $compose exec -T postgres pg_dump -U postgres -d onm --format=custom > \"$1.dump\""
	$compose exec -T postgres pg_dump -U postgres -d onm --format=custom > "$1.dump"
	run gpg --batch --pinentry-mode loopback --passphrase-file "$passphrase_file" \
		--symmetric --cipher-algo AES256 --output "$1.dump.gpg" "$1.dump"
	run rm "$1.dump"
	echo "+ sha256sum \"$1.dump.gpg\" > \"$1.dump.gpg.sha256\""
	sha256sum "$1.dump.gpg" > "$1.dump.gpg.sha256"
}
# A first run, then the runbook's own name: a second run must keep the first.
first="$backup_dir/onm-20000101T000000Z"
backup "$first"
echo "+ name=\"\$backup_dir/onm-\$(date -u +%Y%m%dT%H%M%SZ)-\$\$\""
name="$backup_dir/onm-$(date -u +%Y%m%dT%H%M%SZ)-$$"
[ ! -e "$name.dump" ] && [ ! -e "$name.dump.gpg" ] || fail "$name exists"
backup "$name"
[ -s "$first.dump.gpg" ] && [ -s "$first.dump.gpg.sha256" ] || fail "a second backup removed the first"
set -- "$backup_dir"/onm-*.dump.gpg
[ "$#" = 2 ] || fail "want two archives in $backup_dir, have $#"
pass "a second backup run keeps the first archive"
# The first archive must stay older than the second for "ls -t" in the restore.
touch -d '2000-01-01 00:00:00' "$first.dump.gpg"
run $sudo install -m 0600 -o "$(id -u)" -g "$(id -g)" "$secrets/master_key" "$key_dir/onm-master-key"

for f in "$name.dump.gpg" "$name.dump.gpg.sha256" "$key_dir/onm-master-key"; do
	mode=$(stat -c %a "$f")
	[ "$mode" = 600 ] || fail "$f has mode $mode, want 600"
	pass "$(basename "$f") mode 0600"
done
[ ! -e "$name.dump" ] || fail "the unencrypted dump was left behind"
if gpg --batch --list-packets "$name.dump.gpg" 2>/dev/null | grep -q 'literal data'; then
	fail "the archive opened without the passphrase"
fi
pass "the archive does not open without its passphrase"
if cmp -s "$passphrase_file" "$key_dir/onm-master-key"; then fail "the passphrase is the master key"; fi
pass "the archive passphrase is not the master key"

# --- 3. loss and restore on a "new host" -----------------------------------
# An altered archive with a matching checksum: the integrity check of
# Restore, step 4, must refuse it.
tampered=$work/tampered.dump.gpg
cp "$name.dump.gpg" "$tampered"
size=$(stat -c %s "$tampered")
printf '\001' | dd of="$tampered" bs=1 seek=$((size - 40)) conv=notrunc 2>/dev/null
if gpg --batch --pinentry-mode loopback --passphrase-file "$passphrase_file" --decrypt "$tampered" >/dev/null 2>&1; then
	fail "an altered archive passed the decryption check"
fi
rm -f "$tampered"
pass "an altered archive fails the decryption check"

section "lose the deployment"
run $compose down --volumes --remove-orphans
# Same-host restore (Restore, step 1): the old secrets are still there, so
# bootstrap refuses until they are moved aside.
if $sudo sh "$work/original/bootstrap-secrets.sh" >/dev/null 2>&1; then
	fail "bootstrap-secrets.sh overwrote existing secrets"
fi
old=$work/secrets-before-restore
run $sudo mv "$work/original/secrets" "$old"
run $sudo mkdir -m 0700 "$work/original/secrets"
run $sudo cp "$old/.gitignore" "$work/original/secrets/"
$sudo sh "$work/original/bootstrap-secrets.sh" >/dev/null || fail "bootstrap after moving the old secrets aside"
$sudo cmp -s "$repo/deploy/compose/secrets/.gitignore" "$work/original/secrets/.gitignore" ||
	fail "the new secrets directory lost its .gitignore"
pass "same host: bootstrap works once the old secrets are moved aside, .gitignore kept"
$sudo rm -rf "$old"
$sudo rm -rf "$work/original"
pass "the original stack, its volumes and its secrets are gone"

section "restore (BACKUP_RESTORE.md, Restore)"
compose=$(stack restored)
current=$compose
secrets=$work/restored/secrets
$sudo sh "$work/restored/bootstrap-secrets.sh" >/dev/null
# Runbook commands, as written there.
run $sudo install -m 0400 -o 65532 -g 65532 "$key_dir/onm-master-key" "$secrets/master_key"
echo "+ archive=\$(ls -t \"\$backup_dir\"/onm-*.dump.gpg | head -n 1)"
# Mirrors the runbook's command; the archive names are fixed, plain ASCII.
# shellcheck disable=SC2012
archive=$(ls -t "$backup_dir"/onm-*.dump.gpg | head -n 1)
[ "$archive" = "$name.dump.gpg" ] || fail "newest archive is $archive, want $name.dump.gpg"
run sha256sum -c "$archive.sha256"
echo "+ gpg --batch --pinentry-mode loopback --passphrase-file \"$passphrase_file\" --decrypt \"$archive\" > /dev/null"
gpg --batch --pinentry-mode loopback --passphrase-file "$passphrase_file" --decrypt "$archive" > /dev/null ||
	fail "the archive failed the decryption check"
run $compose up -d --wait postgres
echo "+ gpg --batch --pinentry-mode loopback --passphrase-file \"$passphrase_file\" --decrypt \"$archive\" | $compose exec -T postgres pg_restore -U postgres -d onm --exit-on-error"
gpg --batch --pinentry-mode loopback --passphrase-file "$passphrase_file" --decrypt "$archive" |
	$compose exec -T postgres pg_restore -U postgres -d onm --exit-on-error || fail "pg_restore failed"
run $compose up -d onm-server
wait_ready

# --- 4. verification -------------------------------------------------------
section "verify the restore (BACKUP_RESTORE.md, Verify)"
echo "+ $compose exec -T onm-server /onm-server vault verify"
vault_verify "after the restore"
run $compose exec -T onm-server /onm-server audit verify || fail "audit verify failed after the restore"
pass "audit verify"
after=$(counts)
echo "rows after the restore: $after"
# The restore adds no rows by itself; "vault verify" and the logins below add
# audit records, so compare the users and vault entries exactly and the audit
# records as "at least".
[ "${after%% *}" = "${before%% *}" ] || fail "users: before $before, after $after"
[ "${after##* }" = "${before##* }" ] || fail "vault entries: before $before, after $after"
a_before=$(echo "$before" | sed 's/.*audit=\([0-9]*\).*/\1/')
a_after=$(echo "$after" | sed 's/.*audit=\([0-9]*\).*/\1/')
[ "$a_after" -ge "$a_before" ] || fail "audit records: before $a_before, after $a_after"
pass "users and vault entries restored, $a_after audit records (were $a_before)"
echo "+ $compose exec -T postgres psql -U postgres -d onm -Atc \"SELECT kek_id, count(*) FROM onm.vault_entry GROUP BY kek_id\""
kek_after=$($compose exec -T postgres psql -U postgres -d onm -Atc "SELECT kek_id, count(*) FROM onm.vault_entry GROUP BY kek_id")
echo "$kek_after"
[ "$kek_after" = "$kek_before" ] || fail "key ids: before $kek_before, after $kek_after"
pass "the entries are still wrapped by the same key id"

rm -f "$jar"
api POST /api/v1/auth/login "$(jq -nc --arg u "$admin_name" --arg p "$admin_pw" '{username: $u, password: $p}')"
expect_code "administrator login after the restore" 200
api POST /api/v1/auth/logout
rm -f "$jar"
api POST /api/v1/auth/login "$(jq -nc --arg u "$user_name" --arg p "$user_pw" '{username: $u, password: $p}')"
expect_code "user login after the restore" 200

# --- 5. a wrong master key -------------------------------------------------
section "a wrong master key fails vault verify"
wrong=$work/wrong-key
mkdir -p "$wrong"
chmod 0755 "$wrong"
(umask 077 && openssl rand -hex 32 > "$wrong/master_key")
$sudo chown 65532:65532 "$wrong/master_key"
$sudo chmod 0400 "$wrong/master_key"
echo "+ $compose run --rm --no-deps -e ONM_MASTER_KEY_FILE=/run/wrong/master_key -v $wrong:/run/wrong:ro onm-server vault verify"
if $compose run --rm --no-deps -e ONM_MASTER_KEY_FILE=/run/wrong/master_key -v "$wrong:/run/wrong:ro" \
	onm-server vault verify > "$work/wrong.out" 2>&1; then
	cat "$work/wrong.out"
	fail "vault verify passed with a wrong master key"
fi
cat "$work/wrong.out"
grep -q 'do not decrypt with this master key' "$work/wrong.out" || fail "vault verify failed for another reason"
pass "vault verify refuses the wrong master key"

echo
echo "restore smoke test passed"
