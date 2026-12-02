# ADR-013: Device identity reconciliation

- **Status:** Proposed (the detailed algorithm spec is M0.5-04)
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
The same device can appear several times: through several IPs, through LLDP from neighbours, or through ARP or FDB entries. Duplicates corrupt inventory and topology.

## Decision (outline)
1. Every collector output is an immutable `Observation` that carries identifiers and evidence.
2. A **reconciler** maps observations to a `Device` using weighted identifiers, in precedence order: vendor serial number/chassis serial; LLDP chassis-ID (MAC subtype); SNMP `sysObjectID` + `sysName` + base MAC; set of interface MACs; management IP (weak, never sufficient alone).
3. A match above the merge threshold attaches the observation. A conflicting strong identifier creates a **merge candidate** for operator review, never a silent merge.
4. Endpoints (hosts seen only through ARP/FDB/DHCP) are keyed by MAC per site and are promoted to `Device` when they become managed.
5. Every merge and split is audited and reversible.

## Consequences
Golden test fixtures (duplicates, MAC changes, stacked switches, VRRP/HSRP virtual IPs, VMs) are required before implementation is accepted.
