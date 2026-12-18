#!/bin/sh
# Compose stack for the end-to-end test (CARD-M1-48; PRD §6; SPEC-004 SEC-004,
# SEC-064).
#
#   stack.sh up     copy deploy/compose into $E2E_STACK_DIR, generate its
#                   secrets, block the stack's outbound traffic, start it
#   stack.sh logs   the server log (the test reads the setup token from it)
#   stack.sh down   remove the stack, its volumes, the firewall rule and the
#                   directory
#
# The stack is its own Compose project (onm-e2e) on 127.0.0.1:$E2E_HTTPS_PORT,
# so a deployment on the same host is never touched. It differs from
# deploy/compose only by a second Compose file that shortens the session idle
# timeout to its minimum, 5 minutes, for the session expiry test.
#
# Outbound traffic: a rule in Docker's DOCKER-USER chain rejects every new
# connection that a container on the stack's networks opens to anything outside
# them; answers to connections from the host (the published port) still pass.
# A probe container on the server's network checks that a connection to a
# public address fails. With E2E_REQUIRE_EGRESS=1 (CI) the same probe must
# succeed before the rule is added, so the check cannot pass by accident.
#
# Needs: docker with Compose v2, the image from "make image", openssl, iptables
# and sudo when not run as root.
#
# Environment: E2E_STACK_DIR (required), ONM_IMAGE (onm-server:dev),
# E2E_HTTPS_PORT (18443), E2E_HTTP_PORT (18080), E2E_PROBE_ADDRESS (1.1.1.1),
# E2E_REQUIRE_EGRESS.
set -eu

repo=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
dir=${E2E_STACK_DIR:?set E2E_STACK_DIR}
export ONM_IMAGE="${ONM_IMAGE:-onm-server:dev}"
export ONM_HTTPS_PORT="${E2E_HTTPS_PORT:-18443}"
export ONM_HTTP_PORT="${E2E_HTTP_PORT:-18080}"
export ONM_PUBLISH_ADDRESS=127.0.0.1
probe_address=${E2E_PROBE_ADDRESS:-1.1.1.1}
project=onm-e2e
compose="docker compose -p $project -f $dir/compose.yaml -f $dir/compose.e2e.yaml"
if [ "$(id -u)" = 0 ]; then sudo=; else sudo=sudo; fi
comment="onm-e2e outbound block"

fail() { echo "stack.sh: $*" >&2; exit 1; }

bridges() {
	for net in backend frontend; do
		id=$(docker network inspect -f '{{.Id}}' "${project}_$net" 2>/dev/null) || continue
		echo "br-$(echo "$id" | cut -c1-12)"
	done
}

# probe: exit status of a TCP connection from the server's network to the
# probe address, port 443, within 5 seconds.
probe() {
	postgres_image=$(docker inspect -f '{{.Config.Image}}' "$($compose ps -q postgres)")
	docker run --rm --network "${project}_frontend" --entrypoint bash "$postgres_image" \
		-c "exec 3<>/dev/tcp/$probe_address/443" >/dev/null 2>&1 &
	pid=$!
	( sleep 5 && kill "$pid" 2>/dev/null ) &
	watchdog=$!
	status=0
	wait "$pid" || status=$?
	kill "$watchdog" 2>/dev/null || true
	return "$status"
}

up() {
	[ ! -e "$dir" ] || fail "$dir exists; run \"stack.sh down\" first"
	docker image inspect "$ONM_IMAGE" >/dev/null 2>&1 || fail "image $ONM_IMAGE not found; run \"make image\" first"
	mkdir -p "$dir/initdb"
	cp "$repo/deploy/compose/compose.yaml" "$repo/deploy/compose/bootstrap-secrets.sh" "$dir/"
	cp "$repo/deploy/compose/initdb/10-onm-roles.sh" "$dir/initdb/"
	chmod 0755 "$dir" "$dir/initdb" "$dir/initdb/10-onm-roles.sh" "$dir/bootstrap-secrets.sh"
	cat > "$dir/compose.e2e.yaml" <<-'EOF'
	# Added by test/e2e/stack.sh: the shortest session idle timeout the server
	# accepts, for the session expiry test (SEC-004).
	services:
	  onm-server:
	    environment:
	      ONM_SESSION_IDLE_TIMEOUT: 5m
	EOF
	chmod 0644 "$dir/compose.yaml" "$dir/compose.e2e.yaml"
	$sudo sh "$dir/bootstrap-secrets.sh" >/dev/null

	$compose up -d --wait postgres
	$compose create onm-server
	if probe; then
		echo "egress control: $probe_address:443 is reachable before the rule"
	elif [ "${E2E_REQUIRE_EGRESS:-}" = 1 ]; then
		fail "egress control: $probe_address:443 is not reachable even before the rule, so the block cannot be checked"
	else
		echo "egress control: $probe_address:443 is not reachable even before the rule (no route here); the check below proves less"
	fi
	for br in $(bridges); do
		$sudo iptables -I DOCKER-USER -i "$br" ! -o "$br" -m conntrack ! --ctstate ESTABLISHED,RELATED \
			-m comment --comment "$comment" -j REJECT
	done
	if probe; then
		fail "outbound connection to $probe_address:443 succeeded with the rule in place"
	fi
	echo "outbound traffic blocked: $probe_address:443 is not reachable from the stack"

	$compose up -d onm-server
	i=0
	until [ "$(curl -sk -o /dev/null -w '%{http_code}' --max-time 5 "https://127.0.0.1:$ONM_HTTPS_PORT/ready" || true)" = 200 ]; do
		i=$((i + 1))
		[ "$i" -le 90 ] || { $compose logs --no-color onm-server; fail "the server was not ready after 90 s"; }
		sleep 1
	done
	echo "stack ready on https://127.0.0.1:$ONM_HTTPS_PORT"
}

down() {
	# Rules first, by their comment, in case the networks are already gone.
	while rule=$($sudo iptables -S DOCKER-USER 2>/dev/null | grep -F -- "--comment \"$comment\"" | head -n 1) && [ -n "$rule" ]; do
		# shellcheck disable=SC2086 # the rule's words are iptables arguments
		eval "$sudo iptables $(echo "$rule" | sed 's/^-A /-D /')"
	done
	if [ -f "$dir/compose.yaml" ]; then
		$compose down --volumes --remove-orphans || true
	fi
	$sudo rm -rf "$dir"
}

case ${1:-} in
	up) up ;;
	logs) $compose logs --no-color onm-server ;;
	down) down ;;
	*) echo "Usage: stack.sh up|logs|down" >&2; exit 2 ;;
esac
