# Project Charter

## Vision
Provide one extensible platform to discover, inventory, monitor and understand multi-vendor IP networks.

## Goals
- Discover devices and network interfaces across IP ranges.
- Maintain a normalized inventory of devices, interfaces, IP addresses and assignments.
- Monitor availability and supported telemetry.
- Build a topology view with confidence/provenance information.
- Support vendor integrations through independently versioned plugins.
- Operate locally without mandatory cloud dependencies.

## Non-goals for M0
- Device configuration changes.
- Replacement for every vendor's native controller.
- Guaranteed support for every device model or firmware.
- Cloud-only operation.

## Principles
Local-first hybrid deployment, plugin-first integration, vendor-neutral core, security by design, observable behavior, documented decisions, and human approval for consequential actions.

## Users and vendors
**Target users:** SMB/office IT, system integrators and device distributors; single site first (ADR-001).

## Initial vendor targets (unchanged)
Generic SNMP, Cisco, MikroTik, Ubiquiti UniFi, HPE/Aruba, Ruijie, Fortinet, TP-Link, Juniper, Ruckus and Hirschmann. Support must be validated per model, firmware and protocol; this list is not a compatibility guarantee.

## Success criteria
A documented architecture and data model, clear M0 backlog, repeatable development workflow, and a handover process that lets another authorized agent continue without relying on private chat history.
