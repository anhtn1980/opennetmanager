# ADR-009: Deployment — Docker Compose, single site

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Decision
The reference deployment is Docker Compose with `onm-server` (Go binary plus embedded UI) and `postgres`, on Linux amd64/arm64. ICMP and raw sockets require `CAP_NET_RAW`. Syslog and trap listeners need UDP 514/162, or mapped high ports. Images are multi-arch and versioned with semver. A native binary plus systemd unit is a secondary option. Kubernetes is not a target for v1.

## Consequences
The install guide, backup/restore and upgrade runbooks are part of the M1/M2 definition of done.

## Amendment 2026-12-02 (ADR-015, decisions A and F)
- From M4 the Compose stack has three services: `onm-server`, `postgres` and `onm-plugins`. `onm-plugins` has no network route to `postgres` and shares only the IPC volume with `onm-server`.
- PostgreSQL publishes no host port. Its passwords are Docker secrets.
- Host networking (needed for raw ARP/L2 sweeps) is an opt-in Compose profile only. By default, ARP and FDB data come from SNMP tables.
