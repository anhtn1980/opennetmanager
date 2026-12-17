#!/bin/sh
# Checks a running Compose deployment (CARD-M1-46; SPEC-004 SEC-073, SEC-074,
# SEC-075): container security settings, published ports, /health and /ready
# within 60 s of the server's start, and the first-start log lines. Run from
# any directory after "make compose-up"; needs docker, jq and curl.
#
# Environment: COMPOSE (docker compose -f <this dir>/compose.yaml),
# ONM_HTTPS_PORT (8443).
set -eu

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
compose=${COMPOSE:-docker compose -f $here/compose.yaml}
port=${ONM_HTTPS_PORT:-8443}
failures=0

fail() { echo "FAIL: $*"; failures=$((failures + 1)); }
pass() { echo "ok:   $*"; }
expect() { # name got want
	if [ "$2" = "$3" ]; then pass "$1 = $2"; else fail "$1 = $2, want $3"; fi
}

server=$($compose ps -q onm-server)
postgres=$($compose ps -q postgres)
[ -n "$server" ] && [ -n "$postgres" ] || { echo "FAIL: the stack is not running"; exit 1; }
s() { docker inspect "$server" --format "$1"; }
p() { docker inspect "$postgres" --format "$1"; }

echo "== onm-server container"
expect "read-only root filesystem" "$(s '{{.HostConfig.ReadonlyRootfs}}')" true
expect "dropped capabilities" "$(s '{{json .HostConfig.CapDrop}}')" '["ALL"]'
expect "added capabilities" "$(s '{{json .HostConfig.CapAdd}}' | jq -c 'map(sub("^CAP_"; ""))')" '["NET_RAW"]'
expect "no-new-privileges" "$(s '{{json .HostConfig.SecurityOpt}}' | jq 'index("no-new-privileges:true") != null')" true
expect "privileged" "$(s '{{.HostConfig.Privileged}}')" false
expect "user" "$(s '{{.Config.User}}')" 65532:65532
expect "running as uid" "$(docker top "$server" -o pid,uid | awk 'NR > 1 { print $2 }' | sort -u | tr '\n' ' ' | sed 's/ $//')" 65532
expect "/tmp is a tmpfs" "$(s '{{json .HostConfig.Tmpfs}}' | jq 'has("/tmp")')" true
expect "data directory is a volume" "$(s '{{json .Mounts}}' | jq -r '.[] | select(.Destination == "/var/lib/onm") | .Type')" volume
expect "network mode is not host" "$(s '{{.HostConfig.NetworkMode}}' | grep -cx host || true)" 0
expect "published container ports" "$(s '{{json .HostConfig.PortBindings}}' | jq -c 'keys')" '["8080/tcp","8443/tcp"]'
expect "management port 9100 published" "$(s '{{json .NetworkSettings.Ports}}' | jq '."9100/tcp" // [] | length')" 0
expect "restarts" "$(s '{{.RestartCount}}')" 0
expect "health check command" "$(s '{{json .Config.Healthcheck.Test}}')" '["CMD","/onm-server","healthcheck"]'

echo "== postgres container"
expect "published ports" "$(p '{{json .NetworkSettings.Ports}}' | jq '[.[] | select(. != null)] | length')" 0
expect "port bindings" "$(p '{{json .HostConfig.PortBindings}}' | jq 'length')" 0
nets=$(p '{{json .NetworkSettings.Networks}}' | jq -r 'keys[]')
expect "networks" "$(echo "$nets" | tr '\n' ' ' | sed 's/ $//')" onm_backend
expect "backend network is internal" "$(docker network inspect onm_backend --format '{{.Internal}}')" true
expect "no-new-privileges" "$(p '{{json .HostConfig.SecurityOpt}}' | jq 'index("no-new-privileges:true") != null')" true
expect "dropped capabilities" "$(p '{{json .HostConfig.CapDrop}}')" '["ALL"]'

echo "== endpoints"
started=$(date -d "$(s '{{.State.StartedAt}}')" +%s)
code() { curl -sk -o /dev/null -w '%{http_code}' --max-time 5 "https://127.0.0.1:$port$1" || true; }
for path in /health /ready; do
	tries=0
	while :; do
		tries=$((tries + 1))
		got=$(code "$path")
		[ "$got" = 200 ] && break
		[ $(($(date +%s) - started)) -le 60 ] || break
		sleep 1
	done
	elapsed=$(($(date +%s) - started))
	if [ "$got" = 200 ] && [ "$elapsed" -le 60 ]; then
		pass "$path 200 within ${elapsed} s of start"
	elif [ "$got" = 200 ] && [ "$tries" = 1 ]; then
		pass "$path 200 (already answering when checked, ${elapsed} s after start)"
	else
		fail "$path answered $got, ${elapsed} s after start (limit 60 s)"
	fi
done
redirect=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --max-time 5 "http://127.0.0.1:${ONM_HTTP_PORT:-8080}/" || true)
case $redirect in
	"307 https://"*|"308 https://"*) pass "plain HTTP redirects to HTTPS ($redirect)" ;;
	*) fail "plain HTTP answered '$redirect', want a redirect to https" ;;
esac

echo "== first-start log"
logs=$($compose logs --no-color onm-server 2>&1)
if echo "$logs" | grep -q '"tls_certificate_sha256":"[0-9A-F:]\{95\}"'; then pass "TLS fingerprint logged"; else fail "TLS fingerprint not in the log"; fi
if echo "$logs" | grep -q 'Setup token: [A-Za-z0-9_-]\{20,\}'; then pass "setup token logged"; else fail "setup token not in the log"; fi

if [ "$failures" -ne 0 ]; then
	echo "$failures check(s) failed"
	$compose ps
	exit 1
fi
echo "all checks passed"
