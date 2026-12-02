# Design Review — 2026-12

- **Status:** Accepted by owner (scope and stack). Some resolutions are still *Proposed* (see the table below).
- **Date:** 2026-12-02
- **Reviewer:** Claude agent (architect role)
- **Decision owner:** Project owner
- **Inputs reviewed:** all 39 M0 documents in the repository at commit `4c1bb53`.

## 1. Summary
The M0 documents set the right principles: local-first, plugin-first, a vendor-neutral core, read-only M0, approval for writes, provenance and confidence for topology, and IP addresses that are not device identity. They stop at the level of principles, though. Personas, scale targets, non-functional requirements, acceptance criteria, an identity-reconciliation design, a plugin protocol and an API contract are all missing. Without those, agents cannot implement in parallel without guessing.

This review records what is missing, the decisions taken with the owner on 2026-12-02, and the follow-up spec work. That spec work is milestone **M0.5 — Design hardening**, which must finish before M1 coding starts.

## 2. Strengths to keep
| Area | Why it is right |
|---|---|
| Local-first (D-001) | SMB/office sites must keep working when the Internet is down. |
| Plugin-first, vendor-neutral core (D-002) | Vendor churn stays out of the domain model. |
| Read-only first (D-003) | Low-risk adoption; integrators can run it on customer networks without change risk. |
| Device ≠ IP (QA-004), AddressAssignment over time | The correct model for DHCP networks and multi-homed devices. |
| Evidence and confidence on topology (QA-006) | Avoids presenting a guess as fact, which is common in competing tools. |
| Per-model vendor support (QA-005) | Honest compatibility claims. |

## 3. Findings and resolutions

| # | Finding | Severity | Resolution | Status |
|---|---|---|---|---|
| F1 | No personas, use cases, scale targets or NFRs. | High | [PRODUCT_REQUIREMENTS.md](../product/PRODUCT_REQUIREMENTS.md) and ADR-001. | Accepted |
| F2 | Scope too narrow for a "multi-purpose LAN management" product: endpoints, VLAN, FDB/ARP, LLDP/CDP, syslog/trap, alerting/notification, config backup and reports are missing. | High | Added to the PRD and placed on Roadmap v2. Config backup (read-only) is in scope (ADR-011). | Accepted |
| F3 | Device identity reconciliation, the hardest problem, is undesigned. | High | ADR-013 defines the identifier precedence and merge rules; the detailed spec is due in M0.5. | Proposed |
| F4 | Data model lacks DiscoveryScope, Job/JobRun, CredentialProfile, Capability, VLAN, FdbEntry, ArpEntry, Neighbor, Endpoint, ConfigSnapshot, AlertRule and Notification, and has no time-series/relational split. | High | Data model v2 spec (M0.5-03); storage split in ADR-003. | Planned |
| F5 | Runtime, database, queue and UI are undecided. | High | ADR-002, 003, 004, 006, 008 and 009. | Accepted |
| F6 | Plugin isolation and packaging are undecided, yet they determine the whole ecosystem. | High | ADR-005: out-of-process plugins over gRPC with Go and Python SDKs and a conformance kit. | Accepted |
| F7 | The API is not contract-first and has no realtime channel. | Medium | ADR-007: OpenAPI 3.1 as source of truth plus SSE for events and job progress. | Proposed |
| F8 | "Hybrid" is vague. | Medium | ADR-012: multi-site means remote collectors that make outbound connections; cloud stays optional. | Proposed |
| F9 | No threat model. A discovery engine is a network scanner and can be abused. | High | Threat model (M0.5-06): scope allow-lists, rate limits, SNMPv3 by default, an encrypted credential vault and an audit trail. | Planned |
| F10 | License undecided, which blocks distribution and partner plugins. | Medium | ADR-010: Apache-2.0. | Accepted |
| F11 | Status lives in five overlapping places (HANDOVER, SESSION_SUMMARY, CURRENT_STATUS, NEXT_ACTIONS and templates), so they drift. | Low | AGENT_WORKFLOW defines one owner per file. SESSION_SUMMARY is deprecated in favour of HANDOVER. | Accepted |
| F12 | The agent process is descriptive, not executable: there are no approval gates, task cards, file ownership or reporting format. | High | ADR-014 and [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md). | Proposed |
| F13 | Over-engineering risk: cloud sync, signed plugins and multi-tenancy planned too early. | Medium | Deferred to M5 or later; single-node first. | Accepted |
| F14 | The engine's own observability (metrics, logs, job health) is not specified. | Medium | NFR section of the PRD; `/metrics` and structured logs from M1. | Accepted |

## 4. Architecture after review

```
                 ┌──────────────── Operator browser (React SPA / PWA) ───────────────┐
                 │                 REST (OpenAPI 3.1) + SSE                           │
┌────────────────▼──────────────────────────────────────────────────────────────────┐
│ onm-server  (Go, single binary, modular monolith)                                  │
│  api · auth/RBAC · audit · inventory · identity-reconciler · topology · monitoring │
│  alerting/notify · config-backup · scheduler (Postgres job queue) · plugin-host    │
│  built-in collectors: ICMP, ARP, SNMP v2c/v3, LLDP/CDP, syslog, trap               │
└───────┬───────────────────────────────┬───────────────────────────────┬────────────┘
        │ SQL                           │ gRPC (local socket)            │ gRPC/mTLS (outbound, M5)
   PostgreSQL                    Plugin processes                 Remote collectors
   (relational + partitioned     (Go / Python SDK: MikroTik,      (other sites, same
    metric tables)                UniFi, Cisco SSH, Fortinet…)     collector code)
```

Principles: one deployable unit for a site (Docker Compose: `onm-server` + `postgres`). Plugins and remote collectors talk to the same versioned collector/plugin protocol. Domain modules are Go packages with explicit interfaces, so they can be split into services later without contract changes.

## 5. Not changed by this review
D-001 to D-004 stay in force. M0 and M1–M5 remain read-only toward managed devices. Device writes are M6 and need a separate owner decision (gate G2).

## 6. Follow-up (M0.5 — Design hardening)
See [ROADMAP.md](../project-management/ROADMAP.md) and [NEXT_ACTIONS.md](../project-management/NEXT_ACTIONS.md).
