# Product Requirements (PRD) — v0.1

- **Status:** Accepted (scope and scale); details are refined per milestone.
- **Date:** 2026-12-02
- **Related:** ADR-001, ADR-011, [Design Review 2026-12](../architecture/DESIGN_REVIEW_2026-12.md)

## 1. Product statement
OpenNetManager is a self-hosted, multi-vendor LAN management platform for small and medium offices. It discovers the network, keeps an accurate inventory and topology, monitors health, alerts, and backs up device configuration. Integrators and distributors can deploy it per customer and extend it with vendor plugins.

## 2. Target users (personas)
| Persona | Context | Primary needs |
|---|---|---|
| **P1 — SMB/office IT admin** | 1 site, 20–300 network devices, mixed vendors, often one person. | See everything that is on the network, know when something breaks, find where a device is plugged in, keep config backups. |
| **P2 — System integrator (SI) engineer** | Deploys and supports many customer sites. | Fast install, a hand-over report for the customer, repeatable per-site deployment; later, a multi-site view. |
| **P3 — Device distributor / vendor partner** | Sells specific brands and wants them well supported. | A plugin SDK, a compatibility matrix, and the ability to ship validated plugins. |
| **P4 — Viewer / management** | Reads reports and dashboards. | Read-only dashboards and exported reports. |

## 3. Scale targets (ADR-001)
| Tier | Network devices¹ | Endpoints² | Interfaces | Reference host |
|---|---|---|---|---|
| **S — v1 target** | ≤ 300 | ≤ 3,000 | ≤ 15,000 | 4 vCPU, 8 GB RAM, 100 GB SSD |
| **M — design headroom** | ≤ 1,000 | ≤ 10,000 | ≤ 50,000 | 8 vCPU, 16 GB RAM, 250 GB SSD |
| **Multi-site (M5)** | ≤ 20 sites via remote collectors, totals within tier M | | | |

¹ Switches, routers, firewalls, APs, controllers, UPS and printers managed via SNMP or an API. ² Hosts seen through ARP, FDB or DHCP but not polled.

## 4. Default collection cadence and retention
| Data | Default interval | Retention |
|---|---|---|
| Availability (ICMP/TCP) | 60 s | raw 30 days |
| Interface counters and status | 5 min (1 min optional for ≤ 100 devices) | raw 30 days; hourly rollup 90 days; daily rollup 13 months (ADR-015 D) |
| Device health (CPU, memory, temperature, PoE) | 5 min | as above |
| Inventory and topology rediscovery | 24 h, plus on demand | history of changes 13 months |
| ARP/FDB/endpoint sightings | 15 min | 90 days |
| Syslog and traps | streaming | 30 days (configurable) |
| Events and alerts | — | 180 days |
| Config snapshots | daily and on change | last 90 versions per device |
| Audit records | — | 13 months (always ≥ 1 year) |
| Observations (raw evidence) | — | 14 days (configurable 7–30) |
| Identity decisions | — | 90 days |

## 5. Capability map
| Domain | Capabilities | Milestone |
|---|---|---|
| Discovery | Authorized scopes (CIDR allow-list), ICMP/ARP sweep, SNMP v2c/v3 probe, credential profiles, scheduled and on-demand jobs | M2 |
| Inventory | Devices, interfaces, IPs, VLANs, modules/serials, firmware, lifecycle, sites/locations, tags, change history | M2 |
| Endpoints | ARP/FDB-based host list with MAC vendor (OUI) lookup, "where is it plugged in", first and last seen | M2 |
| Topology | L2 from LLDP/CDP plus FDB inference, L3 subnets, confidence and evidence, map UI | M2 |
| Monitoring | Availability, interface utilization and errors, device health, dashboards | M3 |
| Events and alerting | Syslog and SNMP trap ingest, alert rules, maintenance windows, notification channels (email, Telegram, webhook) | M3 |
| Reports | Inventory and health report export (PDF/CSV), SI customer hand-over report | M3–M4 |
| Plugins | Out-of-process plugins, Go/Python SDK, conformance kit, compatibility matrix | M4 |
| Config backup (read-only) | Scheduled config pull via plugin (SSH/API), versioned snapshots, diff, secret redaction | M4 |
| Multi-site | Remote collectors, site switcher, aggregated views | M5 |
| Controlled change | Change plan → approval → dry-run → apply → verify → rollback | M6 (separate decision) |
| Later | PWA/mobile, NetFlow/sFlow, full IPAM, AI assistant over inventory | backlog |

## 6. Non-functional requirements
- **Install:** one `docker compose up` on a Linux host; first discovery runs within 15 minutes of starting the installation.
- **Performance (tier S):** a full discovery of a /22 with 300 SNMP devices finishes in ≤ 10 minutes. API p95 is ≤ 300 ms for list endpoints with pagination. The UI's first paint is ≤ 2 s on the LAN.
- **Availability:** essential functions keep working without Internet access. If a plugin crashes, the core does not fail.
- **Security:** see the threat model (M0.5-06). In short: authentication on every endpoint, RBAC, encrypted credential vault, SNMPv3 recommended, TLS, an audit trail and a rate-limited discovery engine.
- **Operability:** the engine exposes Prometheus metrics, writes structured JSON logs with correlation IDs, has backup/restore of DB and vault, and supports versioned upgrades with migrations.
- **Portability:** Linux amd64 and arm64 (mini PC, NAS). Windows is supported only through Docker Desktop for lab use.
- **Localization:** English and Vietnamese UI from M1, using i18n keys and no hard-coded strings.

## 7. Out of scope for v1
Device configuration writes (until M6), cloud-hosted SaaS, multi-tenant isolation within one instance, packet capture/DPI, and replacing vendor controllers.
