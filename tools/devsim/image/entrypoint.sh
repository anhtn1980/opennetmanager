#!/bin/sh
# Adds the fixture addresses to the container's interfaces and runs snmpsim,
# which drops to "nobody" after opening its sockets. Input: /sim, written by
# "devsim" (see sim/plan.go).
set -eu

sim=${SIM_DIR:-/sim}

while read -r address; do
	# The interface whose subnet holds the address.
	network=${address%.*}.0/24
	dev=$(ip -4 -o route show "$network" scope link | awk '{for (i = 1; i < NF; i++) if ($i == "dev") print $(i + 1)}' | head -n 1)
	if [ -z "$dev" ]; then
		echo "devsim: no interface on $network for $address" >&2
		exit 1
	fi
	ip address add "$address/32" dev "$dev"
done < "$sim/addresses"

set --
while read -r argument; do
	set -- "$@" "$argument"
done < "$sim/args"

exec snmpsim-command-responder "$@"
