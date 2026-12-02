# Architecture

## Architectural style
OpenNetManager uses a modular, local-first architecture. A single-node deployment is the initial operational target; services may be separated later without changing domain contracts.

## Logical layers
1. **Experience:** web UI and operator workflows.
2. **API/application:** authentication, authorization, use cases and orchestration.
3. **Domain core:** device, interface, address, discovery, inventory, monitoring and topology models.
4. **Integration boundary:** plugin manager, capability registry and adapter contracts.
5. **Infrastructure:** database, job queue, event delivery, secrets and telemetry.

## Core modules
- Identity & Access
- Discovery & Scheduling
- Device Inventory
- Interface & IPAM-lite
- Monitoring & Events
- Topology
- Plugin Runtime & Registry
- Audit & Operations

## Data ownership
The core owns normalized entities and lifecycle rules. Plugins own protocol-specific communication and mapping into canonical models; they must not create competing vendor-specific copies of core entities.

## Deployment
Local deployment is the default. Hybrid mode may add optional cloud services for remote access, synchronization or fleet-level views. Loss of cloud connectivity must not disable essential LAN operations.

## M0 boundary
M0 is read-only and establishes contracts/specifications. No production runtime or integration is implied by this document.
