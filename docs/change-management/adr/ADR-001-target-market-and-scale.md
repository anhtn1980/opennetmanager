# ADR-001: Target market and scale

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner (scale numbers delegated to agent)

## Context
M0 had no target users or scale, so storage, polling and hardware decisions could not be made.

## Decision drivers
Early adoption by SMB customers, a realistic workload for a single-node deployment, and a path to several sites.

## Options considered
1. Enterprise or ISP scale from the start (10k+ devices). Requires distributed design and is costly.
2. **SMB/office with one site first, multi-site later via collectors.**
3. Home lab only. Too small to be commercially useful.

## Decision
Option 2. Primary users: SMB/office IT, system integrators and device distributors. One site first.
Tier S (v1 target): ≤ 300 network devices, ≤ 3,000 endpoints, on 4 vCPU/8 GB/100 GB SSD.
Tier M (design headroom): ≤ 1,000 devices, ≤ 10,000 endpoints. Multi-site: ≤ 20 sites through remote collectors (ADR-012).
Details are in `docs/product/PRODUCT_REQUIREMENTS.md`.

## Consequences
A single node with PostgreSQL is sufficient and no distributed queue is needed in v1. Performance tests must use a tier-S simulated lab. Designs must not block tier M.

## Follow-up actions
Build a tier-S SNMP simulation fixture (M1).
