# Roadmap — v2 (after Design Review 2026-12)

Milestones are ordered by dependency. Dates are set through GitHub issues once each milestone's specs are approved. Every milestone ends with a status report to the owner (see `docs/development/AGENT_WORKFLOW.md`). Targets: [PRODUCT_REQUIREMENTS.md](../product/PRODUCT_REQUIREMENTS.md).

## M0 — Foundation ✅
Charter, principles, initial architecture, agent conventions.

## M0.5 — Design hardening ✅
**Goal:** specs that are precise enough for multiple agents to implement in parallel.
| ID | Deliverable | Gate |
|---|---|---|
| M0.5-01 | Design review, PRD, ADR-001…014 | G1 ✅ (scope/stack accepted 2026-12-02) |
| M0.5-02 | Owner confirms ADRs 007, 012, 013, 014 (gate matrix) | G1 ✅ (2026-12-02) |
| M0.5-03 | Data model v2 spec — SPEC-001 | G1 ✅ (2026-12-02) |
| M0.5-04 | Identity reconciliation spec + golden fixtures — SPEC-002 | G1 ✅ (2026-12-02) |
| M0.5-05 | Plugin protocol v0 — SPEC-003 (proto, manifest schema) | G1 ✅ (2026-12-02) |
| M0.5-06 | Threat model + SEC-xxx checklist — SPEC-004 | G1 ✅ (2026-12-02) |
| M0.5-07 | OpenAPI v0 for M1/M2 resources — SPEC-005 | G1 ✅ (2026-12-02) |
| M0.5-08 | M1 task cards created as GitHub issues | G0 ✅ (2026-12-02, issues #10–#59) |
| M0.5-09 | Add Apache-2.0 `LICENSE` + `NOTICE` | G2 ✅ (2026-12-02) |

**Exit:** all G1 items are approved and the M1 cards are ready.

## M1 — Walking skeleton (current: 29 of 50 cards merged on 2026-12-17; see [CURRENT_STATUS.md](CURRENT_STATUS.md))
Monorepo (`cmd/`, `internal/`, `api/`, `proto/`, `web/`, `sdk/`, `deploy/`), CI (lint, test, license scan, multi-arch build), config + structured logging + `/health` + `/metrics`, PostgreSQL migrations, auth + RBAC + audit, credential vault, OpenAPI server and generated TS client, UI shell with login and i18n (EN/VI), Docker Compose, SNMP simulator fixtures in CI (tier S).
**Exit:** `docker compose up` → log in → see an empty inventory. CI is green, and the backup/restore runbook is drafted.

## M2 — Discovery, inventory and topology (first useful release, v0.1)
Built-in SNMP collector (not a plugin until M4, ADR-015). Discovery scopes and credential profiles, ICMP/ARP sweep, SNMP v2c/v3 (system, interfaces, IP, VLAN, LLDP/CDP, FDB, ARP, entity MIB), identity reconciler, endpoint list with OUI lookup and "where is it plugged in", L2/L3 topology with confidence and evidence, inventory and topology UI, change history, CSV export.
**Exit:** a tier-S simulated lab is discovered in ≤ 10 min with zero duplicate devices on the golden fixtures. A pilot runs on one real SMB network with authorization.

## M3 — Monitoring, events and alerting (v0.2)
Availability and interface/health polling, partitioned metric storage with rollups and retention, dashboards, syslog and SNMP trap ingest, alert rules and maintenance windows, notifications (email, Telegram, webhook), SSE live updates, PDF/CSV reports, optional TOTP MFA.
**Exit:** load test at tier S passes the NFRs. Alerts fire within 2 polling intervals.

## M4 — Plugin ecosystem and config backup (v0.3)
Plugin host in a separate `onm-plugins` container (ADR-015), supervision, manifest, permissions, `clients.read` for controllers, Go and Python SDKs, conformance kit, first plugins (MikroTik RouterOS API, Ubiquiti UniFi, Cisco IOS/IOS-XE via SSH+SNMP, Fortinet, HPE/Aruba), compatibility matrix, read-only config backup with diff and redaction (ADR-011), SI hand-over report, optional OIDC.
**Exit:** a third party can build a plugin from the docs that passes the conformance kit.

## M5 — Multi-site and production hardening (v1.0)
Remote collectors (outbound mTLS, offline buffering, enrollment), site switcher and aggregated views, signed plugins, upgrade/rollback automation, backup/restore tooling, tier-M load test, security review, release pipeline.
**Exit:** 1.0 release (gate G2).

## M6 — Controlled configuration change (separate owner decision, G2)
Change plans, approval workflow, dry-run/diff, apply via `config.write` plugins, post-change verification, automatic rollback, full audit.

## Backlog after 1.0
PWA/mobile, NetFlow/sFlow, full IPAM and DHCP/DNS integration, AI assistant over inventory and events, anomaly detection, an optional cloud relay for remote access.
