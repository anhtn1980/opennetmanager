# ADR-002: Core runtime — Go modular monolith, single binary

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
The core performs highly concurrent network I/O (ICMP, SNMP, syslog), must run on small hosts (mini PC, NAS, arm64) and must be simple to install for SMBs and integrators.

## Options considered
| Option | Pros | Cons |
|---|---|---|
| **Go** | Goroutines suit polling thousands of targets; static single binary; low memory; mature `gosnmp`; easy cross-compilation for arm64 | Smaller network-automation library ecosystem than Python |
| Python | netmiko/napalm/pysnmp, fast prototyping | Packaging, GIL/performance, higher memory |
| TypeScript/Node | One language with the UI | Weaker SNMP/raw-socket libraries |
| Rust | Performance, safety | Slower development; agents produce less reliable code |

## Decision
Go (latest stable 1.x) for `onm-server` and the remote collector, structured as a **modular monolith**: one binary, with domain modules as packages that have explicit interfaces. The Python ecosystem stays available through out-of-process plugins (ADR-005).

## Consequences
One language for the core and collectors. Module boundaries must be enforced, for example with import-boundary lint rules. Vendor libraries that exist only in Python live in plugins.

## Follow-up actions
Monorepo layout and lint rules (M1-01).
