# ADR-012: Multi-site through remote collectors

- **Status:** Proposed (implementation in M5; contract shape to be confirmed at gate G1)
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
Start with one site and grow to several (ADR-001). "Hybrid cloud" in M0 was vague.

## Decision
Every site runs a **collector** (the same Go code as the built-in collector, packaged as `onm-collector`). Remote collectors open an **outbound** gRPC stream over mTLS to a central `onm-server`, receive jobs, and stream observations back. They buffer data locally while offline. Enrollment uses a one-time token. A cloud-hosted relay is optional and never required for LAN operation. In v1, the built-in collector is simply "site #1".

## Consequences
From M1 on, the code keeps collector logic behind the same interface that will later run remotely. Every observation carries `site_id` and `collector_id`.
