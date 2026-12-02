# SPEC-004: Threat model and security requirements

- **Status:** Approved (G1, owner, 2026-12-02). Open-question recommendations and owner-pending defaults accepted — see [ADR-015](../change-management/adr/ADR-015-m0-5-spec-decisions.md).
- **Author (role):** Architect agent
- **Approver:** Owner/engineer (G1)
- **Related ADRs / PRD sections:** ADR-004, ADR-005, ADR-007, ADR-008, ADR-009, ADR-011, ADR-012, ADR-013; [PRD §5–§7](../product/PRODUCT_REQUIREMENTS.md); [SECURITY_ARCHITECTURE.md](../architecture/SECURITY_ARCHITECTURE.md); [Design Review 2026-12](../architecture/DESIGN_REVIEW_2026-12.md) finding **F9**; [SECURITY.md](../../SECURITY.md)
- **Milestone:** M0.5 (deliverable M0.5-06). Requirements apply from M1 to M5.
- **Date:** 2026-12-02

> All addresses, names and examples in this document are synthetic (RFC 5737 / RFC 1918 documentation ranges, `example.net`). No customer network data is used.

## 1. Problem and goal

OpenNetManager (ONM) holds the most sensitive material on an SMB network: SNMP communities, SSH and API credentials for every switch, router and firewall, full configuration snapshots, and a complete map of the network. Its discovery engine is, functionally, a network scanner. Design Review finding F9 records that there is no threat model yet.

**Goal:** give every later spec, task card and review one shared, citable list of threats and security requirements, so that:

1. implementers know which controls they must build in which milestone;
2. the Reviewer agent can reject a change by citing a requirement ID (`SEC-NNN`);
3. the owner can see and accept the residual risks before M1 coding starts.

**Measurable outcome:** every `SEC-NNN` item tagged for a milestone is checked, with test or review evidence, in that milestone's exit report.

## 2. Scope

### In scope
- The reference deployment of ADR-009 (Docker Compose: `onm-server` + `postgres`) on one Linux host, M1–M5.
- Browser UI, REST/SSE API, core services, built-in collectors, syslog/trap listeners, credential vault and master key, PostgreSQL, out-of-process plugins (ADR-005), notifications, config backup (ADR-011), remote collectors (ADR-012, M5), backups, and the build/release supply chain.
- The optional cloud relay, at boundary level only (it is a post-1.0 backlog item; §3.7).

### Out of scope
- Device **write** operations (M6). This spec only requires that the read-only guarantee holds (SEC-070…072). M6 needs its own threat-model update and a G2 decision.
- Security of the managed devices themselves, and of the customer's LAN beyond what ONM causes.
- A compromised host OS or a malicious root user on the ONM host (assumption A3; residual risk RR-05).
- Multi-tenant isolation inside one instance (PRD §7).

### Assumptions
| ID | Assumption |
|---|---|
| A1 | ONM is deployed inside the customer LAN by people authorized to manage that network. It is not exposed to the Internet; remote access goes through the customer's VPN (or, later, the relay). |
| A2 | The LAN is **not** trusted: any endpoint (guest laptop, compromised PC, IoT device) can send packets to ONM and answer ONM's probes. |
| A3 | The host OS, Docker engine and host root account are trusted. Whoever controls them controls ONM. |
| A4 | Site #1 often has a single administrator (persona P1). Controls that need two people are optional, not required. |
| A5 | Third-party plugins (personas P2, P3) are written by parties the owner does not control. |

## 3. Design (threat model)

### 3.1 Method and rating scale
STRIDE per element of the data-flow diagram, followed by product-specific abuse cases. Ratings:

| Rating | Likelihood (L) | Impact (I) |
|---|---|---|
| 1 Low | Needs privileged position plus rare skill or conditions | Nuisance; no data or credential exposure |
| 2 Medium | Needs LAN access or a valid low-privilege account | Exposure of inventory/topology, loss of availability, integrity damage to monitoring data |
| 3 High | Any LAN host or any user can attempt it with public tools | Exposure of device credentials or master key, use of ONM against third parties, full takeover |

**Risk = L × I**: 1–2 Low, 3–4 Medium, 6–9 **High**. Ratings are *before* mitigation; §3.6 maps each threat to the requirements in §5 that reduce it, and §10 lists what is left.

### 3.2 System, data flows and trust boundaries

```mermaid
flowchart LR
  subgraph TZ0["TZ0 · Internet / third parties (untrusted)"]
    NOTIF["Notification targets<br/>SMTP · Telegram · webhooks"]
    RELAY["Cloud relay<br/>(optional, post-1.0)"]
    UP["Upstream supply chain<br/>images · Go/npm modules · plugin packages"]
  end
  subgraph TZ1["TZ1 · Operator workstation (authenticated user)"]
    BR["Browser<br/>React SPA"]
    AC["Automation client<br/>API token"]
  end
  subgraph TZ2["TZ2 · ONM host (Docker Compose)"]
    subgraph TZ2a["TZ2a · onm-server process (trusted core)"]
      API["API layer<br/>authn · RBAC · SSE"]
      CORE["Core services<br/>scheduler · discovery · reconciler<br/>alerting · config-backup · audit"]
      COLL["Built-in collector<br/>ICMP · ARP · SNMP"]
      LIS["Syslog / trap listeners<br/>UDP 514 / 162"]
      VLT["Vault service<br/>envelope crypto"]
      PH["Plugin host"]
    end
    subgraph TZ2b["TZ2b · onm-plugins container (semi-trusted, M4)<br/>own non-root UID · no caps · no route to postgres"]
      PL["Vendor / controller plugins<br/>Go / Python"]
    end
    subgraph TZ2c["TZ2c · Data at rest"]
      PG[("PostgreSQL<br/>inventory · vault ciphertext<br/>snapshots · audit")]
      MK["Master key file<br/>(Docker secret)"]
    end
  end
  BK["Backup media<br/>(off-host)"]
  subgraph TZ3["TZ3 · Managed network (untrusted LAN)"]
    DEV["Network devices<br/>switches · routers · APs · firewalls"]
    EP["Endpoints<br/>PCs · IoT · guests"]
  end
  subgraph TZ4["TZ4 · Remote site (M5)"]
    RC["onm-collector"]
    RDEV["Remote devices"]
  end

  BR -->|"DF-01 HTTPS · session cookie · SSE"| API
  AC -->|"DF-02 HTTPS · bearer token"| API
  API -->|"DF-03 in-process calls"| CORE
  CORE -->|"DF-04 SQL"| PG
  MK -->|"DF-05 key load at start"| VLT
  CORE --> VLT
  COLL -->|"DF-06 ICMP · ARP · SNMP get/walk<br/>(credentials)"| DEV
  COLL -->|"DF-06 ICMP · ARP"| EP
  DEV -->|"DF-07 syslog · traps (UDP, unauthenticated)"| LIS
  EP -.->|"DF-07 spoofed packets"| LIS
  PH -->|"DF-08 gRPC Unix socket on shared volume<br/>peer-UID check · session token<br/>per-call credentials"| PL
  PL -->|"DF-09 SSH · vendor / controller API<br/>(config.read · clients.read)"| DEV
  RC -->|"DF-10 outbound gRPC · mTLS"| CORE
  RC -->|"DF-06r polling"| RDEV
  CORE -->|"DF-11 SMTP · HTTPS egress"| NOTIF
  PG -->|"DF-12 dump / export"| BK
  MK -.->|"DF-12 key backup (separate)"| BK
  CORE -.->|"DF-13 outbound tunnel (optional)"| RELAY
  UP -->|"DF-14 build · install · update"| TZ2
```

**Trust boundaries crossed** (each is a place where input is validated and identity is checked):

| Boundary | Crossed by | What crosses it |
|---|---|---|
| B1 TZ1 → TZ2a | DF-01, DF-02 | User identity, commands, credentials being entered |
| B2 TZ2a ↔ TZ2b (container boundary `onm-server` ↔ `onm-plugins`, M4) | DF-08 | Device credentials (out); untrusted plugin output incl. controller client sightings (in). The only crossing point is the gRPC Unix socket on a shared volume. IPC directories are mode 2750 and sockets 0660, both owned by the `onm-ipc` group, whose only member is the core UID. Every connection passes an SO_PEERCRED check against the expected core UID, and every RPC carries the per-start session token (SPEC-003 A6). SNMP stays built-in (TZ2a) in M2. |
| B3 TZ2a ↔ TZ2c | DF-04, DF-05 | All persisted data; the master key |
| B4 TZ2 ↔ TZ3 | DF-06, DF-07, DF-09 | Credentials on the wire (out); attacker-controllable device data, syslog and traps (in) |
| B5 TZ4 → TZ2a | DF-10 | Observations from another site; jobs and credentials to that site |
| B6 TZ2 → TZ0 | DF-11, DF-13 | Alert content to third parties; server-initiated requests |
| B7 TZ0 → TZ2 | DF-14 | Code that will run with ONM's privileges |
| B8 TZ2 → backup media | DF-12 | A full copy of everything sensitive |

### 3.3 Asset inventory

| ID | Asset | Where it lives | C / I / A | Why it matters |
|---|---|---|---|---|
| AS-01 | **Device credentials** (SNMP v2c communities, SNMPv3 USM keys, SSH passwords/keys, vendor API tokens) | Vault table (ciphertext), process memory during use, plugin memory per call, the wire | **C: critical**, I: high | Admin access to the whole network. One leak = network compromise. |
| AS-02 | **Master key** and derived KEKs | Key file / Docker secret on host; `onm-server` memory | **C: critical** | Decrypts AS-01 and unredacted AS-03 from any DB dump or backup. |
| AS-03 | **Config snapshots** (redacted by default; unredacted opt-in, ADR-011) | PostgreSQL, exports, backups | C: high, I: medium | Firewall rules, VPN peers, ACLs, local user hashes, sometimes secrets that redaction missed. |
| AS-04 | **Inventory and topology** (devices, firmware versions, serials, L2/L3 map, endpoints by MAC) | PostgreSQL, UI, CSV/PDF reports, SI hand-over reports, SSE | C: high, I: high | An attacker's reconnaissance map: which device runs vulnerable firmware and where it sits. Integrity matters because operators act on it. |
| AS-05 | **Audit log** | PostgreSQL `audit_record` (append-only), optional external forward | **I: critical**, A: high | Only evidence of insider misuse and incident timelines; required for 1 year (PRD §4). |
| AS-06 | User accounts, password hashes, sessions, API tokens, TOTP seeds | PostgreSQL, cookies, automation clients | C: high, I: high | Takeover of ONM = access to AS-01 operations and AS-04. |
| AS-07 | Discovery scopes, credential bindings, rate limits | PostgreSQL | **I: high** | Control what ONM probes; tampering turns ONM into a scanner (AC-01). |
| AS-08 | Events, syslog, traps, metrics | PostgreSQL | I: medium, A: medium | Drive alerts; may contain usernames and IPs (privacy). |
| AS-09 | Notification channel secrets (SMTP, Telegram bot token, webhook HMAC key) | Vault | C: medium | Abuse of the customer's channels; phishing from a trusted sender. |
| AS-10 | Plugin binaries and manifests | Host filesystem, PostgreSQL | I: critical | Code that receives credentials. |
| AS-11 | Remote-collector identities (mTLS keys, enrollment tokens) | Collector host, server CA | C: high, I: high | Impersonating a site; receiving its jobs and credentials. |
| AS-12 | Backups (DB dump, key backup) | Off-host media | C: critical | Sum of AS-01…AS-09 if the key travels with the dump. |
| AS-14 | **Client sightings** from controller plugins (`clients.read`, M4: client MAC, IP, hostname, AP/SSID/switch port, `subject` + `party` first/delegated/third) | PostgreSQL, UI, exports | **C: high (personal data)**, I: medium | Hostnames often contain people's names; MAC + AP + time is a location trail of individuals. |
| AS-13 | Release artifacts and signing identities | GitHub, registry | I: critical | Every installation trusts them. |

### 3.4 Threat actors

| Actor | Position | Typical goal |
|---|---|---|
| TA-1 LAN attacker | Any host on TZ3 (guest Wi-Fi, malware on a PC, rogue IoT) | Harvest credentials sent by ONM, poison data, attack ONM's listeners and web UI |
| TA-2 Low-privilege user | Valid viewer/operator account | Escalate, read secrets, export the network map |
| TA-3 Malicious insider admin | Valid admin account | Scan third parties, exfiltrate credentials or configs, cover tracks |
| TA-4 Plugin author | Code running in TZ2b | Steal credentials, pivot to DB or core, persist |
| TA-5 Supply-chain attacker | Upstream module, base image, CI | Run code in every installation |
| TA-6 Remote / Internet attacker | Phishing link, malicious website in operator's browser, compromised webhook endpoint | CSRF, session theft, SSRF pivot |
| TA-7 Remote-site attacker (M5) | Controls a remote collector host or its LAN | Impersonate site, inject observations, obtain other sites' data |
| TA-8 Backup holder | Access to backup storage or a decommissioned disk | Offline extraction of secrets |

### 3.5 STRIDE analysis

S = Spoofing, T = Tampering, R = Repudiation, I = Information disclosure, D = Denial of service, E = Elevation of privilege. Mitigation column cites §5.

#### 3.5.1 Browser, API and sessions (DF-01, DF-02, API layer)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-01 | S | Credential stuffing / brute force on `/auth/login` | 3 | 3 | **9** | SEC-002, SEC-003, SEC-008 |
| T-02 | S | Default or first-run admin account left reachable on the LAN | 2 | 3 | **6** | SEC-007 |
| T-03 | S | Session theft (cookie via XSS, sniffing on HTTP, fixation, stolen workstation) — AC-07 | 2 | 3 | **6** | SEC-004, SEC-005, SEC-016, SEC-017, SEC-020 |
| T-04 | T | CSRF from a malicious site the operator visits (e.g. "start discovery on 0.0.0.0/0") | 2 | 3 | **6** | SEC-005, SEC-031 |
| T-05 | T/E | Stored XSS from device-sourced strings (`sysDescr`, LLDP names, hostnames, syslog) rendered in UI | 3 | 3 | **9** | SEC-020, SEC-021, SEC-050 |
| T-06 | E | Missing or UI-only authorization; viewer calls admin endpoint; IDOR | 2 | 3 | **6** | SEC-001, SEC-010, SEC-011 |
| T-07 | I | API returns secrets or secret-bearing fields (credential, webhook URL with token) | 2 | 3 | **6** | SEC-023 |
| T-08 | I | Leaked long-lived API token in a script or repo | 2 | 3 | **6** | SEC-006 |
| T-09 | D | Expensive queries / large bodies / SSE connection exhaustion | 2 | 2 | 4 | SEC-018, SEC-019 |
| T-10 | R | User denies having changed a scope or credential | 2 | 2 | 4 | SEC-040, SEC-041 |

#### 3.5.2 Core services, scheduler and discovery engine (DF-03, DF-06)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-11 | E/T | Discovery used against unauthorized ranges (AC-01) | 2 | 3 | **6** | SEC-030…SEC-036 |
| T-12 | I | Credentials sprayed to every host in a scope; a rogue host in scope collects them (AC-03) | 3 | 3 | **9** | SEC-025, SEC-026, SEC-027, SEC-028 |
| T-13 | I | SNMP v2c community sniffed on the wire | 3 | 3 | **9** | SEC-027 (v3 default); residual RR-02 |
| T-14 | T | Hostile device returns crafted SNMP/LLDP data: parser crash, infinite walk, giant tables | 2 | 2 | 4 | SEC-037, SEC-038 |
| T-15 | T | Spoofed LLDP/CDP or identifiers poison topology or force wrong device merges (ADR-013) | 2 | 2 | 4 | SEC-039 |
| T-16 | D | Discovery overloads fragile devices or the LAN (accidental DoS) | 2 | 2 | 4 | SEC-032, SEC-033 |
| T-17 | E | A code path issues SNMP SET or other write before M6 | 1 | 3 | 3 | SEC-070, SEC-071, SEC-072 |
| T-18 | I | Credentials left in job payloads, error messages or logs | 2 | 3 | **6** | SEC-024, SEC-044 |

#### 3.5.3 Syslog and trap listeners (DF-07)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-19 | S | Spoofed traps/syslog create false alerts or hide real ones (AC-06) | 3 | 2 | **6** | SEC-055, SEC-056, SEC-058 |
| T-20 | T | Log injection: CRLF, ANSI escapes, HTML/script, CSV formulas, template syntax in messages (AC-05) | 3 | 2 | **6** | SEC-044, SEC-050, SEC-057 |
| T-21 | D | UDP flood fills disk or queue; alert storm | 3 | 2 | **6** | SEC-056 |
| T-22 | I | Messages contain usernames, client IPs, sometimes secrets (privacy) | 2 | 2 | 4 | SEC-063, SEC-064 |

#### 3.5.4 Plugin host and plugin processes (DF-08, DF-09)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-23 | I | Malicious plugin exfiltrates credentials it receives (AC-02) | 2 | 3 | **6** | SEC-045, SEC-047, SEC-049; residual RR-04 |
| T-24 | E | Plugin escapes to core: reads master key, DB password, other processes, or connects to PostgreSQL | 2 | 3 | **6** | SEC-045, SEC-046 (separate `onm-plugins` container, no route to postgres) |
| T-53 | S/E | Another process (or a second plugin) connects to the shared plugin socket and impersonates the host or a plugin; socket files on the shared volume are swapped | 1 | 3 | 3 | SEC-046 (`onm-ipc` group with dirs 2750 / sockets 0660, SO_PEERCRED check against the core UID, per-start session token) |
| T-54 | I | Controller plugin (`clients.read`) collects more personal data than needed; client lists exported or kept forever; randomised MACs correlated into person tracking | 2 | 2 | 4 | SEC-051, SEC-062, SEC-063 |
| T-55 | T | Controller plugin reports `party=third` devices as managed, or forges sightings to hijack "where is it plugged in" | 2 | 2 | 4 | SEC-048, SEC-039 |
| T-25 | T | Plugin returns forged or oversized observations (fake devices, giant payloads, XSS strings) | 2 | 2 | 4 | SEC-048, SEC-020 |
| T-26 | S | Tampered or impersonated plugin binary (replaced on disk, typo-squatted package) | 2 | 3 | **6** | SEC-049, SEC-081 |
| T-27 | E | Plugin declares or invokes `*.write` before M6 | 1 | 3 | 3 | SEC-047, SEC-072 |
| T-28 | D | Plugin hangs, forks, leaks memory | 2 | 2 | 4 | SEC-045 |
| T-29 | I | SSH/API MITM between plugin and device (no host-key or TLS verification) | 2 | 3 | **6** | SEC-028, SEC-029 |

#### 3.5.5 Vault, master key and PostgreSQL (DF-04, DF-05)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-30 | I | Master key leaks through env var (`docker inspect`, `/proc/*/environ`, crash dumps, support bundles) | 2 | 3 | **6** | SEC-013, SEC-044; owner question Q1 |
| T-31 | I | DB dump or stolen disk reveals credentials | 2 | 3 | **6** | SEC-012, SEC-066 |
| T-32 | T | Ciphertext swapped between records (credential of device A used for B) | 1 | 2 | 2 | SEC-012 (AAD binding) |
| T-33 | I | PostgreSQL reachable from LAN or from plugins with weak password | 2 | 3 | **6** | SEC-046, SEC-075 |
| T-34 | T/R | Admin or attacker with DB access edits/deletes audit rows (AC-08) | 2 | 3 | **6** | SEC-041, SEC-042 |
| T-35 | D | Lost master key = all credentials lost | 2 | 2 | 4 | SEC-014, SEC-066 |

#### 3.5.6 Notifications (DF-11)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-36 | E/I | SSRF via webhook URL to internal services, cloud metadata, devices' web UIs (AC-04) | 2 | 3 | **6** | SEC-059 |
| T-37 | I | Alert payloads leak inventory/config details to third-party services | 2 | 2 | 4 | SEC-061 |
| T-38 | S | Receiver cannot tell real ONM webhooks from forged ones | 2 | 1 | 2 | SEC-060 |
| T-39 | T | Template injection in notification templates | 1 | 2 | 2 | SEC-061 |

#### 3.5.7 Remote collectors (DF-10, M5)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-40 | S | Rogue collector enrolls with a stolen or replayed token | 2 | 3 | **6** | SEC-076 |
| T-41 | S/T | Enrolled collector claims another site's `site_id` or injects fake observations | 2 | 2 | 4 | SEC-077 |
| T-42 | I | Credentials for site A delivered to, or persisted on, collector B | 2 | 3 | **6** | SEC-078, SEC-079 |
| T-43 | E | Compromised server pushes out-of-scope jobs to collectors | 1 | 3 | 3 | SEC-036 |

#### 3.5.8 Backups and exports (DF-12)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-44 | I | Backup leaks secrets: dump and master key stored together, unencrypted (AC-09) | 3 | 3 | **9** | SEC-066, SEC-067 |
| T-45 | I | CSV/PDF/SI hand-over exports spread the network map | 2 | 2 | 4 | SEC-062 |
| T-46 | T | Restore of a tampered backup injects admin users or plugins | 1 | 3 | 3 | SEC-067 |

#### 3.5.9 Supply chain and deployment (DF-14)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-47 | T/E | Compromised dependency or base image (AC-10) | 2 | 3 | **6** | SEC-080…SEC-086 |
| T-48 | T | CI workflow abuse (unpinned actions, secrets exposed to PRs) | 2 | 3 | **6** | SEC-082 |
| T-49 | E | Container over-privileged (root, host network, extra capabilities) widens any RCE | 2 | 3 | **6** | SEC-073, SEC-074 |
| T-50 | I | Secrets committed to repo or baked into images | 2 | 3 | **6** | SEC-085, SEC-075 |

#### 3.5.10 Cloud relay (DF-13, post-1.0)
| ID | STRIDE | Threat | L | I | Risk | Mitigations |
|---|---|---|---|---|---|---|
| T-51 | I/E | Relay operator or relay compromise gains access to every connected site | 2 | 3 | **6** | SEC-087 (design gate) |
| T-52 | D | LAN operation depends on the relay or Internet | 1 | 2 | 2 | SEC-087 |

### 3.6 Abuse cases

Each abuse case names the actor, the path through §3.2, the impact and the controls. "Detect" controls are listed separately from "prevent".

#### AC-01 — Discovery engine used as a scanner against unauthorized ranges
- **Actor:** TA-3 (insider admin), TA-2 escalated, or TA-6 via CSRF.
- **Path:** create a scope such as `198.51.100.0/24` (a third party's public range) or `10.0.0.0/8`, start discovery; or use an on-demand "probe" tool on arbitrary IPs; or let topology-following walk LLDP neighbours into networks nobody authorized. The SNMP sweep also sprays credentials at those hosts (AC-03).
- **Impact:** legal exposure for the customer and the SI; IDS alarms; credentials disclosed to third parties; ONM's reputation as "a scanner".
- **Prevent:** scopes are the only source of targets, enforced at dispatch (SEC-030); size caps and a built-in deny-list, public ranges need an explicit acknowledgement (SEC-031); global and per-target rate limits with compiled-in ceilings (SEC-032); topology-following never leaves scopes (SEC-030); admin-only with step-up and CSRF protection (SEC-005, SEC-011); remote collectors re-check scope (SEC-036).
- **Detect:** scope changes and every job start are audited with size and initiator (SEC-034); security-relevant notifications (SEC-043).

#### AC-02 — Malicious or compromised plugin
- **Actor:** TA-4 (author), TA-5 (upstream of the plugin), TA-3 installing it.
- **Path:** a "MikroTik backup" plugin from a forum is installed. On each `config.read` call it receives the device's SSH password (ADR-005: per call), forwards it to an attacker server, and also tries `psql` against the compose network, reads `/proc/1/environ`, and connects to the plugin socket pretending to be another plugin.
- **Impact:** credential theft for every device the plugin is bound to; possible core compromise.
- **Prevent:** plugins run in the separate `onm-plugins` container (M4) with their own non-root UID, no capabilities, a scrubbed env and resource limits, on a network with no route to PostgreSQL, and `/proc` of the core is not visible (SEC-045); the only channel is the shared-volume socket. Only members of the `onm-ipc` group (the core UID alone) can reach it. Connections pass an SO_PEERCRED check against the core UID, and every RPC needs the per-start session token (SEC-046); credentials only for devices bound to that plugin, one target per call (SEC-047); manifest permissions shown at install, admin + step-up, checksum and (M5) signature (SEC-049); output schema validation (SEC-048).
- **Detect:** per-call credential-use audit (SEC-047); plugin egress declared in manifest and logged (SEC-047).
- **Residual:** a plugin legitimately bound to a device can always misuse that device's credential (RR-04).

#### AC-03 — SNMP community or SSH credential exfiltration
- **Actor:** TA-1 on the LAN.
- **Paths:**
  1. A rogue host takes an IP inside a discovery scope and answers SNMP; ONM tries every credential profile on it, revealing all v2c communities in clear text.
  2. Passive sniffing of v2c traffic on a mirrored port or shared segment.
  3. ARP-spoof a managed switch's IP; the SSH plugin connects and sends the password to the impostor.
  4. With SNMPv3, a rogue responder captures authenticated requests and runs an offline dictionary attack on a weak passphrase.
  5. Exfiltration from ONM itself: API, logs, error messages, backups.
- **Prevent:** credential profiles are bound to scopes and, once a device is identified, only the credential that worked for it is used (SEC-026); SNMPv3 authPriv is the default, v2c is a per-scope opt-in with warning (SEC-027); SSH host-key pinning and fail-closed on change, key-based auth preferred (SEC-028); TLS verification for vendor APIs (SEC-029); minimum passphrase strength for SNMPv3 (SEC-027); secrets write-only via API, redacted in logs (SEC-023, SEC-044).
- **Detect:** new or changed host key, a device answering with a different identity (ADR-013 conflict), a credential working on an unexpected host — all raise events (SEC-028, SEC-039).
- **Residual:** v2c on the wire stays readable to anyone on the path (RR-02).

#### AC-04 — SSRF through webhook notifications
- **Actor:** TA-2/TA-3 who can configure channels, or TA-6 via CSRF.
- **Path:** set a webhook URL to `http://169.254.169.254/latest/meta-data/` (cloud-hosted ONM), `http://127.0.0.1:5432`, a switch's web UI (`http://192.0.2.10/cgi-bin/...`), or a hostname that resolves to a public IP at validation time and a private one at send time (DNS rebinding); then read the response through "test notification" output.
- **Impact:** access to internal services from ONM's network position; reading cloud credentials; triggering device web actions.
- **Prevent:** SEC-059 (scheme allow-list, private/loopback/link-local/managed-scope destinations denied unless admin allow-listed, check at connect time, no redirects, no response body shown, timeouts); admin-only channel configuration with step-up (SEC-011).
- **Detect:** blocked egress attempts logged and audited.

#### AC-05 — Log or syslog injection
- **Actor:** TA-1 (sends syslog/traps), any device with attacker-controlled names (e.g. an AP SSID or a DHCP hostname that later appears in syslog).
- **Path:** a message containing `\n{"level":"info","msg":"admin login ok"}` forges structured log lines; `<img src=x onerror=...>` targets the event view; `=HYPERLINK(...)` targets CSV exports; `{{ .Secrets }}` targets notification templates; ANSI escapes target operators tailing logs.
- **Prevent:** untrusted fields are always JSON-encoded values in logs, never concatenated (SEC-044); escape on render, no HTML from device data (SEC-020, SEC-050); CSV formula neutralisation (SEC-057); templates receive data, not code (SEC-061); length limits (SEC-056).

#### AC-06 — Spoofed traps or syslog
- **Actor:** TA-1.
- **Path:** UDP datagrams with a forged source IP of a core switch: "link down" floods to cause alert fatigue, or "config changed" noise to hide a real change; or a flood to fill disk.
- **Prevent:** source allow-list (known managed devices) by default (SEC-055); per-source and global rate limits, size caps, disk quotas (SEC-056); SNMPv3 authenticated traps/informs and syslog over TLS supported and recommended (SEC-055); alerts from unauthenticated transports are marked as such and never trigger actions other than notifications (SEC-058).
- **Residual:** spoofed UDP from an allowed source IP is indistinguishable on v2c/UDP syslog (RR-01).

#### AC-07 — Session theft
- **Actor:** TA-6, TA-1.
- **Path:** XSS from device data steals a session (blocked by HttpOnly but used to act in-session); HTTP on the LAN sniffed; a shared operator PC left logged in; session fixation; an API token pasted into a ticket.
- **Prevent:** SEC-004 (cookie flags, rotation, timeouts, revocation), SEC-016 (HTTPS by default), SEC-017/SEC-020/SEC-021 (CSP and output encoding), SEC-011 (step-up for sensitive actions so a stolen session cannot immediately read or change credentials), SEC-006 (token prefixes for secret scanning, expiry), SEC-008 (MFA).
- **Detect:** session list per user with IP/user agent; new-login notifications for admins (SEC-043).

#### AC-08 — Insider misuse
- **Actor:** TA-3 (admin, or an SI engineer whose contract has ended), TA-2 (operator).
- **Path:** export the full topology and configs before leaving; enable unredacted snapshots to read firewall secrets; add a credential profile to a scope outside their mandate; create a backdoor admin or long-lived API token; then delete audit rows.
- **Prevent:** least privilege — operators cannot manage credentials, scopes, plugins or users (ADR-008, SEC-010); step-up on sensitive actions (SEC-011); unredacted view/export needs admin + step-up and is audited (SEC-068); exports are audited (SEC-062); token expiry and per-user token listing (SEC-006).
- **Detect:** append-only, hash-chained audit (SEC-041, SEC-042); security notifications for new admins, new tokens, scope expansion, unredacted access, plugin installs (SEC-043); external audit forwarding (SEC-042).
- **Residual:** in a single-admin site, prevention against that admin is impossible; controls are detective (RR-06).

#### AC-09 — Backup leaking secrets
- **Actor:** TA-8.
- **Path:** a `pg_dump` and the `.env` holding `ONM_MASTER_KEY` are copied together to a NAS share or cloud drive; a disposed disk still holds both.
- **Impact:** offline decryption of every device credential and unredacted config.
- **Prevent:** backup tooling encrypts the dump with a backup passphrase/key distinct from the master key, and exports the master key as a separate artifact with a "store apart" instruction (SEC-066); restore verifies integrity and the audit chain (SEC-067); master key never stored in `.env` by default (SEC-013, Q1).

#### AC-10 — Supply chain
- **Actor:** TA-5.
- **Path:** typo-squatted Go/npm module; compromised GitHub Action reading the release token; poisoned base image; a malicious OUI/MIB data update; a plugin's Python dependency.
- **Prevent:** SEC-080 (lockfiles, vulnerability and license scanning), SEC-081 (pinned, minimal base images), SEC-082 (Actions pinned by SHA, least-privilege tokens), SEC-083 (SBOM), SEC-084 (signed images and provenance), SEC-086 (bundled, verified data files); plugin signatures (SEC-049).
- **Residual:** third-party plugin dependencies are outside ONM's CI (RR-10).

### 3.7 Cloud relay (boundary only)
The relay is a post-1.0 backlog item (ROADMAP "Backlog after 1.0"; ADR-012: never required). This spec fixes only its boundary: off by default, outbound-only from the site, no LAN function depends on it, and it must not be able to read or inject API traffic in clear text (end-to-end TLS between operator and site). Before any relay work starts it needs its own spec and an update of this threat model (SEC-087).

### 3.8 Mitigation map to ADRs

| ADR | Security role in this model | Requirements that refine it |
|---|---|---|
| ADR-004 (queue) | Per-target/per-plugin concurrency, timeouts, cancellation | SEC-024, SEC-032, SEC-033 |
| ADR-005 (plugins) | Process isolation, per-call credentials, output validation, `*.write` rejected, signatures M5 | SEC-045…SEC-049, SEC-072 |
| ADR-007 (API) | Contract-first lets authz and validation be checked mechanically | SEC-001, SEC-010, SEC-018 |
| ADR-008 (auth/RBAC) | Argon2id, server sessions, scoped tokens, roles, vault, audit | SEC-001…SEC-015, SEC-040…SEC-043 |
| ADR-009 (deployment) | Single host, `CAP_NET_RAW`, listener ports | SEC-073…SEC-075 |
| ADR-011 (config backup) | Redaction by default, encrypted unredacted opt-in | SEC-068, SEC-069 |
| ADR-012 (collectors) | Outbound mTLS, one-time enrollment | SEC-076…SEC-079, SEC-036 |
| ADR-013 (identity) | Conflicts go to review, merges audited | SEC-039 |

## 4. Contracts

This spec defines no new files. It sets requirements on contracts owned by sibling specs; the names below are proposals for those specs to adopt or reject.

| Contract | Owner | Requirement from this spec |
|---|---|---|
| `api/openapi.yaml` (SPEC for M0.5-07) | Architect | Every operation carries `security` and a required-permission extension (proposed `x-onm-permission`); operations needing step-up are marked (proposed `x-onm-step-up: true`); no schema contains a readable secret field (write-only `writeOnly: true` only). SEC-001, SEC-010, SEC-011, SEC-023 |
| `proto/onm/plugin/v1` (SPEC-003) | Architect | Credentials travel only inside the request for one target; manifest lists capabilities, required permissions (incl. `permissions.ssh_command_allowlist`), network egress needs and a SHA-256; max message size 4 MiB with streaming batches; every RPC carries the per-start session token; no RPC lets a plugin request credentials by ID; `clients.read` sightings carry `subject` + `party`. SEC-045…SEC-049, SEC-051, SEC-071 |
| Data model (SPEC-001) | Architect | `audit_record` append-only with `prev_hash`/`hash`; vault rows store `key_id`, nonce, ciphertext and AAD context; credential profiles bind to scopes; job payloads reference credential IDs, never secrets; separate DB roles for migration and runtime. SEC-012, SEC-024, SEC-026, SEC-041, SEC-075 |
| Audit event catalogue | This spec, §5.5 | Minimum event list in SEC-040. |

## 5. Security requirements checklist

Each item is **testable** and tagged with the milestone by which it must be satisfied. Later milestones keep earlier items in force. "Verify" says how the Reviewer agent checks it: **T** = automated test, **R** = code/config review, **D** = documented runbook or doc.

### 5.1 Authentication and sessions
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-001 | Every API route requires authentication except liveness `/health` (no version or detail), login, first-run setup (while enabled) and static UI assets. Default-deny middleware; a test enumerates all OpenAPI operations and asserts 401 without credentials. | M1 | T |
| SEC-002 | Passwords hashed with Argon2id (default m=64 MiB, t=3, p=1; never below OWASP minimum m=19 MiB, t=2). Minimum length 12, checked against a bundled common-password list (offline). Hash parameters stored per hash for upgrade. | M1 | T |
| SEC-003 | Login throttling per account and per source IP with exponential delay (no permanent lockout that lets an attacker lock out the admin); all failures audited; generic error messages (no user enumeration). | M1 | T |
| SEC-004 | Session cookie: opaque ≥128-bit random ID, `__Host-` prefix, `HttpOnly`, `Secure`, `SameSite=Strict`; server-side store; ID rotated on login and privilege change; idle timeout 30 min and absolute 12 h (configurable within limits); logout and password change invalidate server-side; a user and an admin can list and revoke sessions. | M1 | T |
| SEC-005 | CSRF: all state-changing requests require a CSRF token (or a custom header plus `Origin` check); `GET` never changes state. | M1 | T |
| SEC-006 | API tokens: ≥256-bit random with a recognisable prefix (proposed `onm_`), stored only as a hash, shown once, mandatory expiry (max 365 days), scope ≤ creator's role, revocable, last-used time and IP recorded, listed per user. | M1 | T |
| SEC-007 | No default credentials. The first admin is created with a one-time setup token printed to the server console/log on first start; the setup endpoint is disabled permanently afterwards. | M1 | T |
| SEC-008 | TOTP MFA available for all users, with recovery codes; admins can enforce MFA per role (default for admin: see Q4). | M3 | T |
| SEC-009 | OIDC login uses authorization code + PKCE, validates `iss`, `aud`, `exp`, `nonce`; role mapping is explicit (no default admin); a local break-glass admin remains. | M4 | T |

### 5.2 Authorization
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-010 | RBAC enforced in the application layer for every operation using the permission declared in OpenAPI; CI fails if an operation lacks a declared permission; a role-matrix test (viewer/operator/admin × every operation) runs in CI. Identity reconciliation (SPEC-002): operator and admin may accept/reject merge candidates; split, undo, pin and ambiguity-setting changes are admin-only (proposed default, accepted by owner 2026-12-02, ADR-015). | M1 (identity rules M2) | T |
| SEC-011 | Step-up re-authentication (password, or MFA when enrolled) within the last 5 min for: credential create/update/delete/test, scope create/expand, plugin install/enable, user and role changes, API token creation, notification channel changes, unredacted config view/export, backup export, master-key operations. | M1 (MFA step-up M3) | T |

### 5.3 Credential vault and cryptography
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-012 | Envelope encryption: 256-bit master key → KEK via HKDF-SHA-256; one random DEK per secret; AEAD (AES-256-GCM or XChaCha20-Poly1305) with AAD = record ID + purpose; ciphertext records `key_id` for rotation. Only Go standard library or `golang.org/x/crypto` primitives; no custom crypto. | M1 | T, R |
| SEC-013 | Master key loaded from a file (Docker secret, mode 0400, owned by the service user); server refuses to start if the file is missing, empty or group/world-readable. Never stored in DB, image, logs, crash output or support bundles. **File/Docker secret only** in every supported deployment; an env-var source exists only in dev mode and logs a loud warning at every start (proposed default, accepted by owner 2026-12-02, ADR-015 — Q1). | M1 | T, R |
| SEC-014 | Master-key rotation re-wraps all DEKs without downtime; runbook covers loss (credentials must be re-entered) and rotation. | M1 design (`key_id`), M5 tooling | T, D |
| SEC-015 | Secrets are decrypted only just-in-time in the process that uses them, held for the duration of one call, never cached across jobs, and zeroed best-effort after use. | M2 | R |

### 5.4 Web and API hardening
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-016 | HTTPS by default: TLS 1.2+ only; on first start a self-signed certificate is generated and its fingerprint shown in console and UI; operator certificates supported; plain HTTP only redirects. HSTS when an operator certificate is installed. | M1 | T |
| SEC-017 | Security headers on every response: CSP `default-src 'self'` with no `unsafe-inline` scripts, `frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`. | M1 | T |
| SEC-018 | Request validation against OpenAPI schemas; body size limit 1 MiB by default (explicit larger limits only on import endpoints); problem+json errors without stack traces, SQL or internal paths. | M1 | T |
| SEC-019 | Rate limits per session/token on the API and a cap on concurrent SSE connections per user; SSE uses the same authentication and filters events by the user's permissions. | M2 | T |
| SEC-020 | Every device-, plugin- or network-sourced string (sysName, sysDescr, LLDP fields, hostnames, syslog, trap varbinds, config text) is treated as untrusted and rendered as text only. No `dangerouslySetInnerHTML` or equivalent on such data (lint rule). | M1 | T, R |
| SEC-021 | UI dependencies use no runtime-evaluated templates; no third-party scripts or fonts loaded from the Internet (offline-capable, CSP-compatible). | M1 | R |
| SEC-022 | Outbound HTTP from the core goes only through one egress client that applies SEC-059 rules (no ad-hoc `http.Get`). | M3 | R |
| SEC-023 | No API response ever contains a secret: credentials, tokens, webhook secrets and unredacted configs are write-only or behind SEC-068; responses show metadata only (type, created, last used, fingerprint). Contract test scans responses of fixture objects for canary secret values. | M1 | T |
| SEC-024 | Job rows, queue payloads, SSE events and error messages reference credentials by ID only; a canary-secret test asserts the secret never appears in DB tables other than the vault, nor in logs. | M2 | T |

### 5.5 Discovery, collection and the read-only guarantee
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-025 | Collection credentials are tried in the order configured on the scope and stop at first success; the number of credential attempts per target per job is capped (default 3). | M2 | T |
| SEC-026 | Credential profiles are bound to scopes. A credential is only sent to targets inside a scope it is bound to. Once a device is identified, polling uses only the credential that succeeded for it; trying others again needs an explicit rediscovery. | M2 | T |
| SEC-027 | SNMPv3 authPriv (SHA-2 auth, AES-128+ priv) is the default. v2c is allowed only per scope with admin opt-in and a persistent UI warning; noAuthNoPriv, MD5 and DES are flagged weak. SNMPv3 passphrases must be ≥ 12 characters. | M2 | T |
| SEC-028 | SSH host keys are pinned on first approved contact (operator sees the fingerprint); a changed key fails the job closed and raises an event; key-based authentication is supported and recommended over passwords. | M4 | T |
| SEC-029 | TLS certificate verification is on for vendor HTTPS APIs; self-signed devices use per-device certificate pinning; "skip verify" is a per-device admin opt-in, audited and shown as a warning. | M4 | T |
| SEC-030 | Targets come only from enabled discovery scopes (CIDR allow-list minus exclusions). The check is enforced at the collector dispatch layer for **every** probe path — scheduled jobs, on-demand probes, "test credential", topology follow-up — not only in the UI or API. Neighbours learned via LLDP/CDP/ARP outside scopes are recorded but never probed. The default scope list is empty. | M2 | T |
| SEC-031 | Scope limits: the application enforces max /20 IPv4 per scope and 65,536 addresses per site (raising them needs admin + step-up); the database enforces a hard floor with a CHECK constraint (no scope larger than /16) and `max_rate_pps` ≤ 200 (SPEC-001), so a bypass of the application layer cannot exceed it; IPv6 sweeps are not allowed (explicit addresses or neighbour-learned only); a built-in deny-list (loopback, multicast, broadcast, `0.0.0.0/8`, link-local); non-RFC1918/non-ULA (public) ranges require an extra explicit acknowledgement. | M2 | T |
| SEC-032 | Rate limits with compiled-in hard ceilings of 200 pps ICMP and 50 SNMP requests/s (defaults equal or lower; matches the DB `max_rate_pps` ≤ 200 check), per-target concurrency 1 (configurable to 4), per-scope schedules. Operators can lower limits; only admins can raise them, never above the ceilings. | M2 | T |
| SEC-033 | Every job has a maximum target count and runtime; jobs can be cancelled; cancellation stops traffic within 5 s. | M2 | T |
| SEC-034 | Scope create/change/delete and every discovery job start are audited with initiator, scope, address count, credential profile IDs and rate settings. Scope creation records an attestation ("I am authorized to scan these ranges") with the user's name. | M2 | T |
| SEC-035 | Discovery scopes, credential profiles and plugins can be managed only by admin; operators can run discovery on existing scopes only. Identity merge candidates: operator and admin accept/reject; split, undo, pin and ambiguity changes are admin-only; every such action is audited (SEC-040). | M2 | T |
| SEC-036 | Remote collectors re-validate every job's targets against the scope set for their site, signed by the server, and refuse others. | M5 | T |
| SEC-037 | Protocol parsers (SNMP/BER, LLDP, syslog, trap) have fuzz tests in CI (Go native fuzzing) and must not panic the process; per-request panics are recovered and recorded. | M2 (syslog/trap M3) | T |
| SEC-038 | Bounded collection: per-device limits on walked rows per table (e.g. FDB/ARP 100k), on response size, and on total walk time; exceeding them truncates with an event instead of growing memory. | M2 | T |
| SEC-039 | Device-sourced identifiers never cause a silent merge: conflicts go to the merge-candidate review (ADR-013); a device that answers with a different strong identity than the one pinned to its IP raises the security event `identity.strong_id_changed` (SPEC-002), which feeds SEC-043. | M2 | T |
| SEC-070 | Read-only guarantee (core): the SNMP wrapper exposes only Get/GetNext/GetBulk/Walk; a CI check fails on any use of SET PDUs or SNMP library write methods outside a deny-listed test. | M2 | T |
| SEC-071 | Read-only guarantee (plugins): SDKs expose no write helpers before M6; plugin SSH sessions used for `config.read` accept only commands in the manifest field `permissions.ssh_command_allowlist` (e.g. `show running-config`, `/export`), enforced both by the SDK and by the host; configuration-mode commands are rejected by the host-side SDK layer. | M4 | T |
| SEC-072 | Any manifest declaring a `*.write` capability is rejected at load, and any `*.write` call is rejected at dispatch, until an M6 G2 decision changes this requirement. | M4 | T |

### 5.6 Audit, logging and security notifications
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-040 | `AuditRecord` (actor, actor type user/token/system/plugin, source IP, action, target type and ID, outcome, correlation ID, timestamp, before/after summary without secrets) is written for at least: login success/failure, logout, MFA changes; user, role, session and token changes; credential create/update/delete/test and credential use (aggregated per job and per plugin call); scope changes and discovery job starts; plugin install/enable/disable; notification channel changes; config snapshot unredacted view/export; report and data exports; settings changes; backup/restore; master-key operations; device merge/split. | M1 (events added as features land) | T |
| SEC-041 | The runtime DB role has only `INSERT`/`SELECT` on the audit table (no `UPDATE`/`DELETE`/`TRUNCATE`); retention purge (≥ 1 year) runs under a separate role and is itself audited. | M1 | T |
| SEC-042 | Audit records are hash-chained (`hash = H(prev_hash ‖ record)`) — mandatory from M1; a CLI command verifies the chain. Before a retention job drops an audit partition it writes an **anchor** audit record carrying the last hash of the dropped range, so verification of the remaining chain still succeeds after the purge; audit can be forwarded to an external syslog/SIEM in near-real time. | M1 chain; M5 forwarding | T |
| SEC-043 | Security notifications to a configured security contact for: new admin user or role elevation, new API token, scope expansion, plugin install, unredacted config access, repeated login failures, host-key change, audit-chain verification failure. | M3 | T |
| SEC-044 | Structured JSON logs only: untrusted values are encoded as JSON string fields, never concatenated into messages; a redaction layer removes known secret keys (`password`, `community`, `authKey`, `privKey`, `token`, `secret`, `authorization`, `cookie`, private-key PEM blocks); canary-secret tests cover logs, panics and error responses. | M1 | T |

### 5.7 Plugins
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-045 | Plugins run in a separate `onm-plugins` container (not inside `onm-server`). They are launched by `onm-plugin-runner` under their own non-root UID, which differs from the core's UID and is not a member of the `onm-ipc` group, with all Linux capabilities dropped, `no-new-privileges`, read-only root FS, a scrubbed environment (no DB DSN, no master-key path, no core secrets), a private working directory, and resource limits (CPU, memory, open files, process count) plus per-call timeouts; crashes restart with backoff (ADR-005). SNMP collection stays built into the core in M2. | M4 | T |
| SEC-046 | Plugins cannot reach PostgreSQL or the core except through the plugin socket: the `onm-plugins` container is on a network with no route to `postgres` and never receives DB credentials; `pg_hba` allows only the core's role. The gRPC Unix socket is shared through a volume. IPC directories are mode 2750 and sockets 0660, both owned by the `onm-ipc` group; the core UID is that group's only member (SPEC-003 assumption A6). Every connection is checked with `SO_PEERCRED` against the expected core UID. Every RPC carries a per-start session token generated by the core. Mismatches are rejected and audited, and a test asserts that a third UID can neither connect nor replace the socket. | M4 | T |
| SEC-047 | The host sends a plugin only the credential bound to the single target of the current call, for a capability the manifest declares and the admin enabled. No RPC lets a plugin enumerate or request credentials. Each call is audited (plugin ID and version, device, capability, credential profile ID). The manifest declares expected egress (target devices only, or named vendor cloud endpoints), shown at install. | M4 | T |
| SEC-048 | Plugin output is validated against canonical schemas with size limits (max 4 MiB per message on the plugin socket, larger results as streamed batches; max items per batch) and is attributed to the plugin as provenance; invalid output is rejected and counted. | M4 | T |
| SEC-049 | Plugin installation is admin-only with step-up, shows the manifest's capabilities, permissions and egress, and verifies a SHA-256 checksum. Signature verification is an available policy in M4 and **mandatory** in M5 (ADR-005); running an unsigned plugin after M5 follows Q3. | M4 checksum; M5 signatures | T |

### 5.8 Event ingest (syslog, traps)
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-055 | By default, syslog and traps are accepted only from source IPs of managed devices (plus an admin allow-list); others are dropped and counted. SNMPv3 authenticated traps/informs and syslog over TLS (RFC 5425) are supported and documented as recommended. | M3 | T |
| SEC-056 | Ingest limits: max message size (syslog 8 KiB, trap 64 KiB), per-source and global rate limits, bounded queues with drop counters exposed as metrics, and a disk quota for event storage. | M3 | T |
| SEC-057 | CSV exports neutralise cells starting with `=`, `+`, `-`, `@`, tab or CR; PDF reports render device data as text only. | M2 | T |
| SEC-050 | Event, syslog and trap views render message text as plain text with control characters shown escaped (e.g. `\x1b`, `\n`); no ANSI or HTML interpretation. | M3 | T |
| SEC-058 | Events from unauthenticated transports carry a `source_authenticated=false` flag shown in the UI; alert rules can only send notifications (no automated actions) in M1–M5. | M3 | T |

### 5.9 Notifications and outbound requests
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-059 | Webhook/notification egress: `https` only by default (`http` per channel with admin opt-in); destination resolved and checked **at connect time** (dialer control) against a deny-list — loopback, link-local incl. `169.254.169.254`, RFC 1918, CGNAT, ULA, multicast, the ONM host's own addresses, and all managed discovery scopes — unless the exact host is on an admin allow-list; redirects not followed; 10 s timeout; response body never stored or shown beyond status code. | M3 | T |
| SEC-060 | Webhooks carry an HMAC-SHA-256 signature and timestamp header; secrets for SMTP, Telegram and webhooks live in the vault; SMTP requires STARTTLS/TLS by default. | M3 | T |
| SEC-061 | Notification content is minimised by default (alert name, severity, device display name, time, link); never credentials or config text. Templates are data-only (fixed placeholders), with no access to functions, files or other objects. | M3 | T |

### 5.10 Data protection, exports and backups
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-062 | Inventory/topology/report exports (CSV, PDF, SI hand-over) require the export permission (see Q6), are audited, and carry generation metadata (who, when, instance). | M2 | T |
| SEC-051 | Client sightings from `clients.read` (controller plugins) are personal-ish data: store only the fields in the canonical ClientSighting (MAC, IP, hostname, AP/SSID/port, time, `subject`, `party`) — no traffic stats beyond that, no user identities from captive portals/802.1X unless a later spec approves it; retention 90 days (PRD §4 sightings); no correlation of randomised (locally administered) MACs across sightings into one identity (SPEC-002); client-list exports need the export permission and are audited (SEC-062); devices reported with `party=third` are never promoted to managed devices or probed without being in a scope (SEC-030). | M4 | T |
| SEC-063 | Retention jobs enforce PRD §4 retention for events, syslog, sightings and snapshots; deleting a device deletes its credentials bindings and unredacted snapshots. | M3 | T |
| SEC-064 | No telemetry or phone-home by default; update checks are opt-in. | M1 | R |
| SEC-066 | Backup tooling produces an encrypted DB archive (key/passphrase distinct from the master key) and a separate master-key export; the runbook says to store them apart and never in the same share; files are created mode 0600. | M1 runbook; M5 tooling | D, T |
| SEC-067 | Restore verifies archive integrity and the audit hash chain, and reports any admin users, tokens and plugins it restores. | M5 | T |
| SEC-068 | Unredacted config snapshots (ADR-011 opt-in) are encrypted with vault DEKs; viewing, diffing or exporting them needs admin + step-up and is audited. | M4 | T |
| SEC-069 | Config redaction uses core patterns plus plugin-supplied patterns, with per-vendor redaction fixtures (synthetic) in the conformance kit; a snapshot is stored only after redaction succeeded. | M4 | T |

### 5.11 Deployment and platform
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-073 | `onm-server` container runs as non-root with a read-only root filesystem, `no-new-privileges`, default seccomp, all capabilities dropped except `CAP_NET_RAW` (and `CAP_NET_BIND_SERVICE` only if binding 162/514 directly — high-port mapping preferred). Not privileged. | M1 | T, R |
| SEC-074 | The reference Compose file does not use host networking by default; any L2 feature that needs it ships as an explicit opt-in profile with documented exposure (see Q8). | M2 | R |
| SEC-075 | PostgreSQL publishes no host port by default; passwords are generated at install, delivered as Docker secrets; the runtime role is not superuser and cannot run DDL; migrations use a separate role. `.env.example` contains no real values. | M1 | T, R |

### 5.12 Remote collectors and cloud relay
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-076 | Enrollment tokens are single-use, expire in ≤ 24 h, are bound to one site and stored hashed; enrollment issues a per-collector client certificate from the server's internal CA; certificates rotate before expiry and can be revoked; revocation is checked on every connection. | M5 | T |
| SEC-077 | The server derives `site_id`/`collector_id` from the client certificate, never from message content; observations are schema-validated and rate-limited like plugin output. | M5 | T |
| SEC-078 | Credentials reach a collector only inside the job for a target of its own site; collectors never persist credentials to disk. | M5 | T |
| SEC-079 | The collector's offline buffer (observations) is encrypted at rest with a collector-local key and bounded in size. | M5 | T |
| SEC-087 | No M1–M5 feature depends on Internet or a cloud relay (tested with outbound traffic blocked). Any relay work requires its own spec, G1 approval and an update of this threat model before code. | M5 | T, R |

### 5.13 Supply chain and process
| ID | Requirement | M | Verify |
|---|---|---|---|
| SEC-080 | Lockfiles committed (`go.sum`, `package-lock.json` or equivalent); CI runs `govulncheck`, an OSV/npm advisory scan and a license scan; high/critical findings block merge unless an exception is recorded. | M1 | T |
| SEC-081 | Base images pinned by digest, minimal (static/distroless where possible), rebuilt on upstream security fixes; plugin packages pinned by SHA-256. | M1 | R |
| SEC-082 | GitHub Actions pinned to commit SHAs; `GITHUB_TOKEN` defaults to `contents: read`; no secrets available to workflows triggered from forks; branch protection on `main` requires review and green CI. | M1 | R |
| SEC-083 | An SBOM (SPDX or CycloneDX) is generated for every image build. | M1 | T |
| SEC-084 | Release images and binaries are signed (e.g. Sigstore cosign) with build provenance attestation; checksums published; install docs show how to verify. | M5 | T, D |
| SEC-085 | Secret scanning (e.g. gitleaks) runs in CI and as an optional pre-commit hook; all fixtures are synthetic (documentation IP ranges, `example.net`); fixtures are reviewed for real customer data. | M1 | T |
| SEC-086 | Data files (OUI database, MIBs) are bundled in the image; no runtime downloads by default; optional updates are checksum- and signature-verified. | M2 | R |
| SEC-088 | Any PR touching authentication, RBAC, sessions, vault/crypto, discovery scope or rate limits, plugin host or egress is G1 (AGENT_WORKFLOW §3) and its description cites the `SEC-NNN` items it implements or affects. | M1 | R |
| SEC-089 | This threat model is reviewed at the end of each milestone M1–M5 and whenever a new trust boundary or data flow is added. | M1–M5 | D |
| SEC-090 | Before 1.0: an independent security review/penetration test of the release candidate; GitHub private vulnerability reporting enabled before the repository is made public; SECURITY.md lists supported versions. | M5 | D |

> IDs SEC-052…054 and SEC-065 are reserved for owner-requested additions. IDs are never renumbered or reused.

### 5.14 Requirements by milestone (summary)
| Milestone | Requirement IDs |
|---|---|
| M1 | 001–007, 010–014 (design), 016–018, 020, 021, 023, 040–042 (chain), 044, 064, 066 (runbook), 073, 075, 080–083, 085, 088, 089 |
| M2 | 015, 019, 024–027, 030–035, 037–039, 057, 062, 070, 074, 086 |
| M3 | 008, 011 (MFA step-up), 022, 043, 050, 055, 056, 058–061, 063 |
| M4 | 009, 028, 029, 045–049 (checksum), 051, 068, 069, 071, 072 |
| M5 | 014 (tooling), 036, 042 (forwarding), 049 (signatures), 066 (tooling), 067, 076–079, 084, 087, 090 |

## 6. Non-functional requirements
- Security controls must fit tier S on the reference host (4 vCPU / 8 GB): Argon2id login ≤ 500 ms; vault decrypt overhead ≤ 1 ms per secret; audit hash-chain write overhead ≤ 5% of audit insert time.
- Discovery rate limits in SEC-032 must still allow the PRD target (/22 with 300 SNMP devices in ≤ 10 min). If they do not, raise the default, not the ceiling, and record it.
- Security metrics on `/metrics`: login failures, throttled requests, dropped syslog/trap messages per reason, blocked egress attempts, plugin restarts and rejected outputs, scope-violation rejections (should be zero), audit chain status.
- Retention: audit ≥ 1 year; security logs follow PRD §4.

## 7. Acceptance criteria
- [ ] The owner has answered or deferred every question in §10.2 (G1).
- [ ] Every High-rated threat in §3.5 maps to at least one `SEC-NNN` item or to a residual risk in §10.1.
- [ ] SPEC-001, SPEC-003 and the OpenAPI v0 spec reference the `SEC-NNN` items listed in §4 (or record why not).
- [ ] The M1 task cards cite the M1 items of §5.14; each M1 item is owned by at least one card.
- [ ] At each milestone exit, the report lists that milestone's `SEC-NNN` items with test or review evidence.

## 8. Test plan
- **Unit:** crypto envelope round-trip and AAD-mismatch failure; Argon2id parameters; token hashing; scope membership and deny-list (IPv4/IPv6 edge cases: `/0`, overlaps, exclusions); egress deny-list including DNS rebinding (resolver fixture returning public then private); CSV neutralisation; log redaction with canary secrets.
- **Contract:** OpenAPI operations all have `security` and a permission; no response schema exposes secret fields; plugin manifests with `*.write` rejected (conformance kit).
- **Integration (PostgreSQL, SNMP simulator):** role matrix over every operation; audit grants (UPDATE/DELETE fail); audit chain verify detects an edited row; discovery never sends a packet outside scope (packet capture on simulator network); rate limits respected (measure pps); rogue SNMP responder inside scope receives only the bound credential(s); syslog from non-allowed source dropped; webhook to `127.0.0.1` and `169.254.169.254` blocked.
- **Fuzz:** BER/SNMP decode, syslog parser, trap decoder, plugin output decoder.
- **E2E:** login, CSRF rejection, session timeout and revocation, step-up prompt for credential edit, XSS payload in `sysName` rendered inert.
- **Fixtures needed:** synthetic SNMP simulator devices with hostile strings (`<script>`, CRLF, `=cmd`), oversized tables, a rogue responder; synthetic configs per vendor with known secrets for redaction tests.

## 9. Work breakdown (proposed task cards)
Security work is mostly owned by feature cards; these cards hold the cross-cutting pieces.

| Card | Summary | Owns paths (proposed) | Depends on |
|---|---|---|---|
| SEC-C1 | Auth core: Argon2id, sessions, CSRF, throttling, first-run setup, API tokens (SEC-001…007) | `internal/auth/` | OpenAPI v0, SPEC-001 |
| SEC-C2 | RBAC middleware + OpenAPI permission check + role-matrix test (SEC-010, 011) | `internal/authz/`, `api/` lint rule | SEC-C1 |
| SEC-C3 | Vault + master-key loader (SEC-012…015, 023) | `internal/vault/` | SPEC-001 |
| SEC-C4 | Audit service with append-only grants and hash chain (SEC-040…042) | `internal/audit/`, migration | SPEC-001 |
| SEC-C5 | Logging redaction + canary-secret test harness (SEC-024, 044) | `internal/logging/`, `test/canary/` | — |
| SEC-C6 | HTTP hardening: TLS bootstrap, headers, body limits, validation (SEC-016…018) | `internal/httpserver/` | — |
| SEC-C7 | CI security gates: vuln/license scan, gitleaks, SBOM, Action pinning (SEC-080…083, 085) | `.github/workflows/` | — |
| SEC-C8 | Compose hardening (SEC-073, 075) | `deploy/compose/` | — |
| SEC-C9 (M2) | Scope enforcement + rate limiter at dispatch (SEC-030…036) | `internal/discovery/scope/` | SPEC-001 |
| SEC-C10 (M3) | Egress client with SSRF protection (SEC-022, 059) | `internal/egress/` | — |

## 10. Risks and open questions

### 10.1 Residual risks (after all SEC items)
| ID | Risk | Rating after controls | Why it remains / owner action |
|---|---|---|---|
| RR-01 | Spoofed UDP syslog/traps from an allowed source IP are accepted. | Medium | UDP has no source authentication; only SNMPv3 traps and syslog/TLS fix it, and many SMB devices lack them. Accept. |
| RR-02 | SNMP v2c communities are readable by anyone on the path. | Medium–High where v2c is used | Protocol limit. Mitigated by v3 default and warnings; customers on old gear will keep v2c. Accept with warning. |
| RR-03 | SNMPv3 auth passphrases can be attacked offline by a rogue responder in scope. | Medium | USM design. Mitigated by passphrase length and per-device credential pinning. Accept. |
| RR-04 | A plugin can misuse the credentials it legitimately receives for its targets. | Medium (High before M5 signatures) | Process isolation limits blast radius but not intended use. Only trust/signing and review reduce it. |
| RR-05 | Root on the ONM host, or a container escape, yields the master key and all credentials. | High impact, Low likelihood | Out of scope by A3. Optional KMS/TPM-backed key is future work. |
| RR-06 | A single admin can misuse ONM and the controls are only detective. | Medium | A4: no second person. External audit forwarding (M5) and security notifications help. |
| RR-07 | Self-signed TLS on first start trains users to accept certificate warnings; first-use MITM possible. | Medium | Fingerprint shown on console; docs push operator certificates. |
| RR-08 | Topology/inventory are visible to every viewer. | Low–Medium | By design (P4 persona). Q6 decides export rights. |
| RR-09 | Raw ARP/L2 discovery may need host networking, widening exposure of the container. | Medium if enabled | Opt-in profile only (SEC-074, Q8). |
| RR-10 | Third-party plugin dependencies (e.g. Python packages) are outside ONM's CI and SBOM. | Medium | Signing proves who published, not what they bundled. Conformance kit could add an SBOM requirement later. |

### 10.2 Open questions for the owner
After the cross-review of SPEC-001…004, every recommendation below is written into the requirements as the **proposed default, accepted by owner 2026-12-02, ADR-015**. Q2 is resolved by the cross-spec default (C6).

| # | Question | Recommendation (proposed default) | ADR affected |
|---|---|---|---|
| Q1 | ADR-008 allows the master key as "a file or environment variable". Env vars leak through `docker inspect` and `/proc`. Drop the env-var option? | File/Docker secret only; env var dev-only with a loud warning (applied in SEC-013). | ADR-008 amendment |
| Q2 | **Resolved by default (cross-spec C6):** plugins run in a separate `onm-plugins` container with no route to `postgres`, shared-volume socket, peer-UID check and per-start session token (SEC-045, SEC-046). Owner confirms at G1. | — | ADR-005 / ADR-009 amendment |
| Q3 | After M5 makes signatures mandatory, may an admin still run an unsigned plugin (local development, in-house plugins)? | Yes, via an explicit per-plugin override with step-up, audit and a permanent UI banner. | ADR-005 clarification |
| Q4 | Should MFA be mandatory for the admin role once TOTP exists (M3)? | Yes by default for admin, with recovery codes; configurable off with a warning. | ADR-008 amendment |
| Q5 | Block webhooks to private/RFC 1918 destinations by default? Many SMB webhook targets (chat servers, ticketing) are internal. | Block by default; admin adds exact hosts to an allow-list. | — |
| Q6 | May **viewers** export inventory/topology/reports (persona P4 wants exported reports)? | Add an `export` permission granted to operator and admin by default, assignable to viewers. | ADR-008 (roles) amendment |
| Q7 | Are the default scope and rate limits acceptable: /20 per scope, 65,536 addresses per site, 200 pps ICMP, 50 SNMP req/s? Should public ranges be allowed at all? | Accept defaults; allow public ranges only with an extra acknowledgement (SI scenarios with public-addressed devices). | — |
| Q8 | Raw ARP sweeps need L2 access (host networking). Default to SNMP-learned ARP/FDB tables only, with host networking as an opt-in profile? | Yes. | ADR-009 clarification |
| Q9 | Hash-chain the audit log from M1 (small cost) rather than M5? | Yes, M1; external forwarding M5. | — |
| Q10 | Allow SNMP v2c at all, or v3 only? F9 says "SNMPv3 by default". | Allow v2c per scope with opt-in and warning; SMB hardware often supports only v2c. | — |
| Q11 | Enable GitHub private vulnerability reporting on the repository now, so SECURITY.md's reporting path works? | Yes. | — (SECURITY.md update by Reporter) |
