# SPEC-003: Plugin protocol v0 (`onm.plugin.v1`)

- **Status:** In review (G1)
- **Author (role):** Architect agent
- **Approver:** Owner/engineer (G1: plugin-protocol contract)
- **Related ADRs / PRD sections:** ADR-005 (out-of-process gRPC plugins), ADR-004 (job queue, timeouts, concurrency), ADR-008 (credential vault), ADR-011 (config backup via `config.read`), ADR-012 (remote collectors), ADR-013 (identity reconciliation); PRD §3 (scale), §4 (cadence), §5 (Plugins, Config backup), §6 (NFR); Design Review 2026-12 finding F6.
- **Milestone:** M0.5 (design hardening), item M0.5-05. Implementation: host and generic SNMP plugin from M2 (see Q5), SDKs and conformance kit in M4.
- **Contract files:**
  - [`proto/onm/plugin/v1/plugin.proto`](../../proto/onm/plugin/v1/plugin.proto): service and request/response messages
  - [`proto/onm/plugin/v1/observation.proto`](../../proto/onm/plugin/v1/observation.proto): normalized observations with provenance
  - [`proto/onm/plugin/v1/common.proto`](../../proto/onm/plugin/v1/common.proto): versions, capabilities, targets, credentials, errors
  - [`proto/onm/plugin/v1/options.proto`](../../proto/onm/plugin/v1/options.proto): the `sensitive` field option
  - [`schemas/plugin-manifest.schema.json`](../../schemas/plugin-manifest.schema.json), with the example [`schemas/examples/plugin-manifest.example.json`](../../schemas/examples/plugin-manifest.example.json)
  - [`schemas/simulator-fixture.schema.json`](../../schemas/simulator-fixture.schema.json): device simulator fixture descriptor

> **Naming.** "Protocol v0" is the status of this draft. The wire package is `onm.plugin.v1` (major 1) from the start, so the first stable release does not need a package rename. See §3.12 for what may change while the draft lasts.

## 1. Problem and goal

OpenNetManager depends on vendor plugins written by the project, by integrators (P2) and by distributors (P3). ADR-005 fixed the shape: plugins are separate executables, the core launches and supervises them, and they talk gRPC over a local socket. What is still missing is the contract itself: how a plugin starts and proves it is compatible, how credentials reach it without being stored, which capabilities exist, how observations stream back, what errors look like, how plugins are packaged and versioned, and how a third party proves a plugin conforms.

**Goal.** Define `onm.plugin.v1` precisely enough that four groups can work in parallel without guessing: the core plugin host, the Go SDK, the Python SDK and the first plugin (generic SNMP).

**Measurable outcomes**
- A plugin built with either SDK passes the conformance kit (§3.15) against the reference simulator fixtures.
- On the tier-S reference host (4 vCPU, 8 GB), the generic SNMP plugin completes a full discovery of 300 simulated devices in ≤ 10 minutes (PRD §6), with protocol overhead ≤ 5 % of wall time.
- A crashing or hanging plugin never takes the core down. The core detects it within 15 s and restarts it with backoff.
- No credential is ever written to disk or to logs by the plugin or by the host. This is verified by canary tests.

## 2. Scope

### In scope
- Process lifecycle: launch, launch handshake, version negotiation, `Handshake`/`Configure` RPCs, health, supervision, restart with backoff, shutdown.
- Transport and local security: socket and pipe permissions, the per-launch session token, per-call credential delivery.
- The capability model for reads: `inventory.read`, `interfaces.read`, `neighbors.read`, `fdb.read`, `arp.read`, `metrics.read`, `config.read`. `*.write` is reserved and rejected.
- Calls: `Probe` and `Collect`, with timeouts, cancellation, concurrency limits, observation streaming and core-side validation.
- The error model, plugin logs and plugin self-telemetry.
- Packaging, directory layout, install flow and the signature-policy hook.
- Compatibility and versioning rules for the proto, the manifest and plugins.
- Outlines of the Go and Python SDKs, the conformance-kit test list and the device-simulator fixture format.

### Out of scope
- Any device write: `config.write`, restore, provisioning. These come in M6 at the earliest and need a G2 decision plus a new spec.
- The collector ↔ server protocol for remote collectors (ADR-012). It reuses `observation.proto` but gets its own spec (M5).
- How the core stores and reconciles observations (SPEC-001, SPEC-002), redacts configs (ADR-011 implementation) or enforces scopes and rate limits (SPEC-004). This spec only defines the hand-off points.
- Availability polling (ICMP/TCP), syslog and SNMP traps. These are core functions in v1, not plugin capabilities. Vendor parsers for syslog and traps may become a future capability.
- A plugin marketplace or remote plugin download. Plugins are installed from a local file.
- OS-level sandboxing (seccomp, Landlock, network namespaces). This is noted as open question Q3 and coordinated with SPEC-004.

## 3. Design

### 3.0 Overview

```
 ┌──────────────────────── onm-server / onm-collector (core) ────────────────────────┐
 │ scheduler/queue ──► plugin-host ──► supervisor (one per plugin instance)          │
 │                       │  ▲               │ spawn, stdin token, health, restart    │
 │   credential vault ───┘  │ validated     │                                        │
 │   (per-call resolve)     │ observations  ▼                                        │
 │                       validator ◄── gRPC client ═══ UDS / named pipe ═══╗         │
 └───────────────────────────────────────────────────────────────────────╫─────────┘
                                                                          ║ onm.plugin.v1
                                              ┌───────────────────────────╨─────────┐
                                              │ plugin process (gRPC server, SDK)   │
                                              │  Probe / Collect ──► device (SNMP,  │
                                              │  SSH, HTTPS) — only Target.address  │
                                              └─────────────────────────────────────┘
```

- **One process per plugin per collector.** A process is not started per device or per call. Concurrency happens inside the process (§3.4).
- **Plugin = gRPC server, core = client.** This matches go-plugin and keeps plugins stateless between calls.
- **Plugins never touch the database.** They return observations. The core validates them, stamps provenance and hands them to reconciliation (SPEC-002) and storage (SPEC-001).

### 3.1 Process lifecycle

#### 3.1.1 States (core supervisor)

```
 INSTALLED ─enable─► STARTING ─line ok─► HANDSHAKING ─ok─► CONFIGURING ─ok─► READY ◄──► DEGRADED
     ▲                  │  ▲                  │                 │              │
     │               fail  │ backoff elapsed  fail             fail        crash / 3 failed health
     │                  ▼  │                  ▼                 ▼              ▼
  disable ◄── STOPPED ◄── STOPPING        CRASHED ──► BACKOFF ──(5 crashes / 15 min)──► FAILED
                            ▲ disable / upgrade / core shutdown                (admin re-enable,
                                                                                 or auto-retry after 1 h)
```

`NOT_CONFIGURED` is a sub-state of CONFIGURING. The process is alive but `Configure` failed, so no calls are routed to it and the admin sees an event.

#### 3.1.2 Launch

1. The core resolves the package directory (§3.11) and the executable for its platform (`runtime.executables["linux-amd64"]`, or `python -m <entry_module>` for `runtime.type = python`).
2. It creates a per-instance socket directory with mode `0700`, owned by the core user: `/run/onm/p/<instance-id>/`. `<instance-id>` is 8 random base32 characters, which keeps paths under the 108-byte `sun_path` limit. It also creates a scratch directory `/var/lib/onm/plugin-tmp/<instance-id>/` with mode `0700`, wiped on stop.
3. It spawns the process with:
   - **cwd** = the package directory (read-only);
   - **a minimal environment.** The core's environment is **not** inherited. Only `PATH`, `LANG=C.UTF-8`, `TZ=UTC` and the variables below are set:

| Variable | Value | Purpose |
|---|---|---|
| `ONM_PLUGIN_MAGIC_COOKIE` | fixed constant `d1f0c3a5-onm-plugin` | Lets the SDK refuse to run when started by hand ("This binary is an OpenNetManager plugin…", exit 2). This is not a security control. |
| `ONM_PLUGIN_PROTOCOL_MAJORS` | e.g. `1` | Majors the core supports, comma-separated. |
| `ONM_PLUGIN_SOCKET_DIR` | socket directory path | Where the plugin creates its socket. |
| `ONM_PLUGIN_TMP_DIR` | scratch directory path | The only writable location. |
| `ONM_PLUGIN_INSTANCE_ID` | instance ID | For logs. |
| `ONM_PLUGIN_LOG_LEVEL` | `debug`/`info`/`warn`/`error` | Initial log level. |

   - **stdin**: a pipe. The core writes exactly one line, `{"session_token":"<43-char base64url of 32 random bytes>"}\n`, and then keeps the pipe **open**. The token goes through stdin, not the environment, so that it does not appear in `/proc/<pid>/environ`. When stdin reaches **EOF** (the core has died or closed it), the plugin must exit within 5 s. This replaces `PR_SET_PDEATHSIG` and works on every OS.
   - **stdout**: a pipe reserved for the launch line.
   - **stderr**: a pipe for structured logs (§3.10).
   - Linux: a new process group (`setpgid`) so the whole tree can be killed, `RLIMIT_CORE=0`, and `Pdeathsig=SIGKILL` as a second safety net. Windows: a Job Object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`.

#### 3.1.3 Launch handshake (stdout line)

Within **10 s** of start, the plugin writes exactly one line to stdout:

```
ONM1|<protocol-major>|<network>|<address>|grpc
```

- `ONM1`: the launch-line format version.
- `<protocol-major>`: the highest major present both in `ONM_PLUGIN_PROTOCOL_MAJORS` and in what the plugin implements. If there is none, the plugin writes a message to stderr and exits with code **3**.
- `<network>`: `unix` or `npipe`.
- `<address>`: for `unix`, an absolute path that **must** be inside `ONM_PLUGIN_SOCKET_DIR`; for `npipe`, `\\.\pipe\onm-<instance-id>-<random>`.

Example: `ONM1|1|unix|/run/onm/p/k3v9q2xa/plugin.sock|grpc`

The core rejects the line, kills the process and treats it as a crash if any of these happen: it is malformed, it points outside the socket directory, it names an unsupported major, or it does not arrive in time. Anything written to stdout after this line is logged as a warning and discarded.

**Exit codes:** `0` normal shutdown; `1` unexpected error; `2` not launched by the core (cookie missing); `3` no common protocol major; `4` startup failure (for example the socket cannot be created).

#### 3.1.4 Version negotiation

There are two levels:
1. **Major**: chosen in the launch line (above). Before launch, the core already refuses a package whose manifest `protocol.major` it does not support.
2. **Minor**: set in the `Handshake` RPC. The core sends `core_protocol` and the plugin answers with `plugin_protocol`. The effective minor is `min(core.minor, plugin.minor)`. Before launch, the core refuses a package whose manifest `protocol.min_minor` is greater than the core's own minor. RPCs, fields and features introduced in minor *n* are used only when the effective minor is ≥ *n*. Optional behaviour is also gated by the `core_features`/`plugin_features` string sets. Unknown feature strings are ignored.

The `Handshake` RPC also checks identity. `plugin_id`, `plugin_version` and `capabilities` must equal the manifest, and the response must not contain a write capability. On any mismatch the core kills the process, marks it FAILED (with no restart loop) and raises the event `plugin.manifest_mismatch`. `granted_capabilities` tells the plugin which subset the admin enabled. The SDK refuses calls for any other capability with `ERROR_CODE_UNSUPPORTED_CAPABILITY`.

After `Handshake`, the core calls `Configure` with the admin's plugin configuration, which has already been validated against the manifest `config_schema`. It calls `Configure` again on every change, with an increasing `revision`. When `Configure` succeeds, the instance becomes READY.

#### 3.1.5 Health

- The core calls `Health` every **10 s** with a **2 s** deadline.
- `SERVING` keeps the instance READY. `DEGRADED` routes calls normally but shows a warning in the UI. `NOT_SERVING` stops routing calls; if it lasts more than 5 minutes, the core restarts the plugin.
- **3 consecutive** failed or timed-out health calls count as a hang. The core kills the process tree and treats it as a crash.
- Process exit at any time is a crash, unless the core asked for a shutdown.

#### 3.1.6 Supervision and restart

- **Backoff** after a crash: `delay = min(1 s × 2^(n−1), 5 min)` with ±20 % jitter, where *n* is the number of consecutive crashes. The counter resets after 10 minutes in READY.
- **Circuit breaker**: 5 crashes within 15 minutes move the instance to **FAILED**, raise the event `plugin.failed` (with the last 50 stderr lines, redacted), and stop restarts. An admin can re-enable it. The core also retries once per hour automatically (configurable; 0 disables auto-retry).
- **In-flight calls on a crash** fail with a retryable `plugin_unavailable` reason. The job queue (ADR-004) retries them under its normal retry policy. A run never hangs because of a dead plugin.
- **Memory watchdog**: the core samples the RSS of the process tree every 10 s. If it exceeds `limits.max_memory_mb` × 1.5 for 3 samples in a row, the core restarts the plugin and raises `plugin.memory_exceeded`. If cgroup v2 delegation is available, the core may set `memory.max` instead (Q3).
- **Hung calls**: see §3.4.

#### 3.1.7 Shutdown

1. The core stops routing new calls to the instance.
2. It calls `Shutdown{grace_period, reason}`. The default grace period is 10 s; for `reason = upgrade`, it is the longest remaining call deadline, capped at 60 s.
3. The plugin stops accepting calls (`UNAVAILABLE`), lets in-flight calls finish or cancels them before the grace period ends, closes the listener, removes its socket and exits with code 0.
4. If the process is still alive when the grace period ends, the core sends SIGTERM to the process group (Windows: closes the job). After a further 5 s it sends SIGKILL.
5. The core removes the socket and scratch directories.

### 3.2 Transport and security

- **Transport**: gRPC (HTTP/2) over a Unix domain socket on Linux and macOS, or a named pipe on Windows. There is no TCP listener. A plugin that opens a listening TCP or UDP socket fails conformance (C-SEC-07).
- **Socket permissions**: the socket lives in a `0700` directory owned by the core user. The plugin creates the socket with mode `0600`. A named pipe gets a DACL that grants access only to the SID of the core process user, and is created with `FILE_FLAG_FIRST_PIPE_INSTANCE` to prevent squatting.
- **Session token**: every RPC from the core carries the metadata `onm-session-token: <token from stdin>`. The SDK interceptor compares it in constant time and rejects a mismatch with `UNAUTHENTICATED`. Defence in depth: on Linux the SDK also checks `SO_PEERCRED`, and the peer UID must equal its own. Together these stop another local process from using the plugin as a confused deputy, for example to scan the network with its own credentials.
- **Message size**: both sides set the maximum receive message size to 4 MiB.
- **Per-call metadata**: `onm-call-id` (UUID, the correlation ID used in logs), `onm-job-id` and `onm-run-id` when present.
- **TLS**: none on the local socket, because the socket is local and its permissions protect it. Remote collectors use mTLS on their own link (ADR-012), not on the plugin socket.

#### 3.2.1 Credential delivery (never at rest in the plugin)

- The core resolves a `Credential` from the vault (ADR-008) **for each call** and places it in `ProbeRequest.credential` or `CollectRequest.credential`. Each access is audited by the core as `credential.used` with `credential_ref`, `plugin_id`, target and `call_id`.
- Fields that carry secrets have the custom option `[(onm.plugin.v1.sensitive) = true]` (`options.proto`). The SDKs and the core's gRPC logging interceptor use this option to redact values automatically. Nobody has to maintain a field list by hand.
- **Plugin obligations.** The SDKs enforce these where they can, and the conformance kit checks them:
  1. Keep credentials in memory only for the call's duration. Do not cache them across calls, not even in memory. (Derived secrets such as SNMPv3 localized keys count as credentials; see Q6.)
  2. Never write credentials to disk, including temp files and crash dumps. The SDK sets `RLIMIT_CORE=0` and, on Linux, `prctl(PR_SET_DUMPABLE, 0)`.
  3. Never log them, and never put them in `PluginError.message`/`details`, telemetry labels or observations.
  4. Do not reuse a device session (SSH/HTTP) across calls in v0. Each call opens and closes its own sessions. Non-secret caches, such as the SNMPv3 engine ID per target, are allowed.
- SSH host keys and TLS certificate pinning: the core passes the pinned fingerprints. The plugin reports the presented fingerprint (`presented_key_fingerprint`) and fails with `ERROR_CODE_HOST_KEY_MISMATCH` on a mismatch. Trust-on-first-use is decided by the core and audited, never by the plugin.
- The plugin configuration (`Configure`) must never contain secrets. This is a review rule for manifests; the conformance kit flags `config_schema` properties named `*password*`, `*secret*`, `*token*`, `*community*` or `*key*`.

#### 3.2.2 Process hardening (v0)
- The plugin runs as the same OS user as the core, inside the core container, with `no-new-privileges`. Running it under a separate UID or sandbox is open question Q3.
- Filesystem: the package directory is read-only (`0555`/`0444`). The only writable path is `ONM_PLUGIN_TMP_DIR`. v0 enforces this by convention plus conformance tests (canary credential not found on disk); enforcement by an OS sandbox is Q3.
- Network: a plugin must contact only `Target.address` (and the port from its manifest `permissions.network`). The core's scope allow-list (SPEC-004) decides which targets are ever sent. In v0, egress is not filtered at the OS level. Conformance test C-SEC-06 checks behaviour against the simulator, and `CollectSummary.device_requests` is audited.

### 3.3 Capability model

| Capability (manifest string) | Enum | Observation bodies allowed | Typical source | Default deadline |
|---|---|---|---|---|
| `inventory.read` | `CAPABILITY_INVENTORY_READ` | `device`, `module`, `vlan` | SNMPv2-MIB, ENTITY-MIB, Q-BRIDGE-MIB, vendor API | 120 s |
| `interfaces.read` | `CAPABILITY_INTERFACES_READ` | `interface` | IF-MIB, IP-MIB | 120 s |
| `neighbors.read` | `CAPABILITY_NEIGHBORS_READ` | `neighbor` | LLDP-MIB, CISCO-CDP-MIB | 60 s |
| `fdb.read` | `CAPABILITY_FDB_READ` | `fdb_entry` | BRIDGE-MIB, Q-BRIDGE-MIB | 120 s |
| `arp.read` | `CAPABILITY_ARP_READ` | `arp_entry` | IP-MIB ipNetToPhysicalTable | 60 s |
| `metrics.read` | `CAPABILITY_METRICS_READ` | `metrics` | IF-MIB counters, HOST-RESOURCES, vendor MIBs | 30 s |
| `config.read` | `CAPABILITY_CONFIG_READ` | `config_chunk` | SSH CLI, vendor API (ADR-011) | 180 s |

Rules:
- Each capability is **permissioned separately**. When enabling a plugin, the admin grants a subset of its manifest capabilities, and that grant is audited. Only granted capabilities are routed to the plugin.
- **Writes are reserved and rejected.** The enum reserves numbers 100–199 and defines no write value. The manifest schema rejects any `*.write` string. In addition, independently of the schema, the core rejects at install time any manifest whose `capabilities` or `default_timeouts` contains a string matching `\.write$`, and it rejects a `Handshake` response that contains an unknown capability number ≥ 100. Enabling writes requires the M6 G2 decision, a new spec and a new minor version.
- New read capabilities (8–99) are additive and introduced with a minor version bump.
- The body type of each observation must match a capability **requested in that call**. A body that does not match is dropped and counted as a violation (§3.5).

### 3.4 Calls, timeouts, cancellation and concurrency

**RPC deadlines** (set by the core as gRPC deadlines):

| RPC | Default | Max |
|---|---|---|
| `Handshake`, `Configure` | 10 s | 10 s |
| `Health`, `GetTelemetry` | 2 s | 2 s |
| `Probe` | 15 s | 60 s |
| `Collect` | sum of the deadlines of the requested capabilities (manifest `limits.default_timeouts`, else the §3.3 defaults), clamped by admin settings | 600 s |
| `Shutdown` | grace + 1 s | 61 s |

**Cancellation.** The core cancels a call through the gRPC context: the job was cancelled, the deadline passed, or the core is shutting down. The plugin must stop device I/O and end the call within **5 s** (the cancel grace). The SDKs pass the context into the SNMP, SSH and HTTP helpers. If a call has not ended 5 s after cancellation, the core counts it as a **hung call**, abandons the stream and frees the concurrency slot. **3 hung calls within 10 minutes** trigger a restart.

**Concurrency limits** (all enforced by the core; the plugin also enforces its own maximum):
1. **Per instance**: `min(manifest limits.max_concurrent_calls, HandshakeResponse.max_concurrent_calls, admin setting)` concurrent `Probe` + `Collect` calls. Extra calls wait in the core's queue, not in the plugin. If a plugin receives more calls than its maximum, it returns `RESOURCE_EXHAUSTED`.
2. **Per target device**: by default one call at a time per device across **all** plugins. This protects small devices; the value is configurable per credential profile or device. Within a call, `CollectOptions.max_device_sessions` (default 1) limits parallel sessions to the device.
3. **Device politeness**: `CollectOptions.max_requests_per_second` comes from the scope and rate-limit policy (SPEC-004). The SDK helpers apply it as a token bucket.
4. **Per call**: `CollectOptions.max_observations`. The default is 200,000, which covers an FDB of 16k MACs × several VLANs. When it is reached, the plugin stops, emits a `RESOURCE_EXHAUSTED` issue and reports the capability as `OUTCOME_PARTIAL`.

**One target per call.** v0 has no multi-target batching. At the tier-S 5-minute cadence (300 devices), metrics need about 1 call per second; with 1-minute polling for 100 devices, about 1.7 calls per second. Both are trivial for local gRPC.

### 3.5 Streaming of observations

- `Collect` is server-streaming. The stream carries `ObservationBatch`, `CollectIssue`, `CollectProgress` and, **as the last message**, `CollectSummary`.
- **Batching**: at most 1,000 observations and at most 1 MiB serialized per batch. The SDK emitter flushes a batch when it is full, after 250 ms or at the end of a capability.
- **Backpressure**: this comes from HTTP/2 flow control. The SDK emitter blocks while the stream's send window is full. It never buffers without bound: at most 2 batches are pending per call.
- **Ordering**: `Observation.sequence` increases strictly within a call, starting at 1. Chunks of a config snapshot are sent with consecutive `chunk_index` values (they may interleave with other observations). Capabilities may be collected in any order.
- **Completion semantics.** In `CollectSummary.results`, a capability with `OUTCOME_COMPLETE` is a **full snapshot** of that table (for example the entire FDB). The core may therefore infer absences, such as a MAC that has disappeared or an interface that was removed. `OUTCOME_PARTIAL` or `OUTCOME_FAILED` means **no absence may be inferred** from that call. This rule is essential for correct "first/last seen" handling (SPEC-001, SPEC-002).
- **A stream without a summary**, whether it ended OK, with an error or after a cancel, is treated as `OUTCOME_PARTIAL` for every requested capability. If the stream ended OK but without a summary, the core also counts a protocol violation.
- **Core-side validation** happens before anything is persisted. An observation that fails a check is dropped, the counter `onm_plugin_observation_violations_total{reason}` is incremented, and an issue is attached to the run:
  - the body type matches a requested capability (§3.3);
  - provenance is present, `confidence` is in [0, 1] and `observed_at` is no more than 5 minutes in the future and no earlier than the call start minus 5 minutes;
  - the core-stamped fields (`plugin_id`, `plugin_version`, `site_id`, `collector_id`, `job_id`, `run_id`, `target_address`) are **overwritten** with authoritative values, and any non-empty value that differs counts as a violation;
  - formats: MACs (lower-case, colon-separated), IP literals, VLAN 1–4094 (0 allowed in FDB), metric names (canonical catalogue or `x.<plugin>.` prefix), at most 8 labels, strings of at most 4 KiB except `ConfigChunk.data` (at most 256 KiB);
  - `ConfigChunk` sequence and SHA-256 integrity.
  If more than 1 % of a call's observations (and at least 100) violate the rules, the run is marked `protocol_violation` and the event `plugin.protocol_violation` is raised.
- **Provenance and ADR-012.** `site_id` and `collector_id` travel in both `HandshakeRequest` and `CollectRequest`. The SDK copies them into every `Provenance`. Because the core stamps them, observations stay correct even when a collector is remote.

### 3.6 Canonical metric catalogue (initial, `metrics.read`)

| Name | Kind | Unit | Resource |
|---|---|---|---|
| `device.uptime` | gauge | `s` | device |
| `device.cpu_utilization` | gauge | `%` | device (label `cpu` optional) |
| `device.memory_used` / `device.memory_total` | gauge | `By` | device or `entity_id` |
| `device.temperature` | gauge | `Cel` | `entity_id` |
| `device.psu_ok` / `device.fan_ok` | gauge | `1` (1 = ok, 0 = fault) | `entity_id` |
| `device.poe_power_used` / `device.poe_power_budget` | gauge | `W` | device or `entity_id` |
| `interface.in_octets` / `interface.out_octets` | counter | `By` | interface |
| `interface.in_unicast_packets` / `interface.out_unicast_packets` | counter | `1` | interface |
| `interface.in_multicast_packets` / `interface.in_broadcast_packets` (and `out_`) | counter | `1` | interface |
| `interface.in_errors` / `interface.out_errors` | counter | `1` | interface |
| `interface.in_discards` / `interface.out_discards` | counter | `1` | interface |
| `interface.oper_up` | gauge | `1` (1 = up) | interface |
| `interface.speed` | gauge | `bit/s` | interface |
| `interface.poe_power` | gauge | `W` | interface |

Counters are raw values. The core computes rates and handles 32-bit and 64-bit wraps and resets (using `device.uptime`). Plugins should prefer HC (64-bit) counters. Vendor metrics use the form `x.<plugin-short-name>.<name>` and are stored only if an admin enables them. The catalogue is versioned with the core. Names are never renamed, only deprecated.

### 3.7 `config.read` (ADR-011)
- `CollectOptions.config_kinds` selects `running` (the default) and/or `startup`.
- Content is sent as `ConfigChunk`s of at most 256 KiB. The last chunk carries `sha256` and `total_size`.
- **Redaction is done by the core**, so there is one tested implementation and one set of rules. Plugins send the content as read, keep it only in memory and never persist it. Content travels only over the local socket. A plugin may normalize volatile lines (timestamps, "Last configuration change at …") only when its manifest documents this, so that diffs are stable. Unredacted storage is the admin opt-in described in ADR-011.
- The SDK SSH helper handles prompts, disables paging (`terminal length 0` and equivalents), handles enable mode with `enable_secret`, pins the host key and strips ANSI sequences.

### 3.8 `Probe` and plugin routing
Discovery (M2) first runs the generic SNMP plugin, which provides `sysObjectID`, `sysDescr` and similar facts. For each enabled plugin whose `supported_devices` match (by `sys_object_id_prefixes` or vendor/model), the core calls `Probe` with those facts in `known`. The plugin with the highest `match_score` (ties: `lab_tested` > `field_tested` > … > `untested`, then admin priority) becomes the device's primary plugin for each capability it returns. Generic SNMP is the fallback. An admin can pin a plugin per device. Every routing decision is recorded with its evidence.

### 3.9 Error model

**Fatal errors** end the RPC with a gRPC status, and the SDK attaches a serialized `PluginError` in the binary trailer `onm-error-bin`. **Non-fatal problems** are sent as `CollectIssue` messages while the stream continues, and they are reflected in the `CollectSummary` capability results.

| `ErrorCode` | gRPC status | Retryable (default) | Notes |
|---|---|---|---|
| `INTERNAL` | `INTERNAL` | yes (once) | Plugin bug; counted against plugin health. |
| `INVALID_REQUEST` | `INVALID_ARGUMENT` | no | Core bug or version skew; raises an event. |
| `UNSUPPORTED_CAPABILITY` | `UNIMPLEMENTED` | no | Capability not implemented or not granted. |
| `UNSUPPORTED_DEVICE` | `FAILED_PRECONDITION` | no | Triggers re-routing to another plugin. |
| `TARGET_UNREACHABLE` | `UNAVAILABLE` | yes | |
| `AUTH_FAILED` | `UNAUTHENTICATED`¹ | no | Raises `credential.auth_failed`; avoids lockouts. |
| `DEVICE_PERMISSION_DENIED` | `PERMISSION_DENIED` | no | For example the SNMP view excludes the MIB. |
| `TIMEOUT` | `DEADLINE_EXCEEDED` | yes | |
| `CANCELLED` | `CANCELLED` | n/a | |
| `RATE_LIMITED` | `RESOURCE_EXHAUSTED` | yes, after `retry_after` | |
| `PARSE_ERROR` | `DATA_LOSS` | no | Includes the firmware string in `details` for the compatibility matrix. |
| `RESOURCE_EXHAUSTED` | `RESOURCE_EXHAUSTED` | yes | Plugin-side limit. |
| `HOST_KEY_MISMATCH` | `FAILED_PRECONDITION` | no | Security event; admin must re-pin. |
| `NOT_CONFIGURED` | `FAILED_PRECONDITION` | yes | |

¹ An `UNAUTHENTICATED` status **without** `onm-error-bin` means the session token was rejected (a host bug or an attack), not a device authentication failure. The core treats it as a security event.

Rules: `message` is English, short and safe to show to an admin. It never contains secrets or raw device output beyond 200 characters. `retryable` and `retry_after` from the plugin override the defaults. The job queue still applies its own maximum number of attempts (ADR-004).

### 3.10 Logging and telemetry from plugins

**Logs.** Plugins write **JSON lines to stderr**, one object per line, at most 16 KiB per line:

```json
{"ts":"2026-12-02T10:15:00.123Z","level":"info","msg":"walk finished","call_id":"…","capability":"interfaces.read","target":"192.0.2.10","rows":48}
```

- The required keys are `ts` (RFC 3339 UTC), `level` and `msg`. `call_id` is required inside a call. Other keys are free-form, and their values are strings, numbers or booleans.
- The core reads stderr and re-emits each line into its own structured log with `plugin_id`, `plugin_version`, `instance_id` and `collector_id` added. Lines that are not JSON are wrapped as `{"level":"info","msg":<raw>,"raw":true}`.
- **Rate limit**: 200 lines/s per instance with a burst of 1,000. Excess lines are dropped and counted in `onm_plugin_log_lines_dropped_total`.
- **Redaction (defence in depth)**: the core masks the values of the current call's credentials if they appear verbatim in a log line. The match is exact on secrets of at least 4 characters; the line is replaced with `«redacted»` and the counter `onm_plugin_secret_leak_total` is incremented. This counter must stay at 0, and any increment raises the event `plugin.secret_leak`.
- Log level changes: v0 requires a restart (the variable `ONM_PLUGIN_LOG_LEVEL`). A `SetLogLevel` RPC may be added in a later minor.

**Telemetry.** `GetTelemetry` is scraped by the core every 30 s. The core re-exports the result on its Prometheus endpoint with the labels `plugin_id`, `plugin_version` and `collector_id`. Names start with `onm_plugin_` or `x_`, and there are at most 200 series per instance. The SDKs provide these automatically: `onm_plugin_calls_total{rpc,capability,code}`, `onm_plugin_call_duration_seconds` (summary: count and sum), `onm_plugin_device_requests_total{protocol}`, `onm_plugin_in_flight_calls` and `onm_plugin_observations_emitted_total{capability}`.

The core itself exposes `onm_plugin_up`, `onm_plugin_restarts_total`, `onm_plugin_state{state}`, `onm_plugin_hung_calls_total`, `onm_plugin_observation_violations_total{reason}`, `onm_plugin_secret_leak_total` and `onm_plugin_handshake_duration_seconds`.

### 3.11 Packaging, directory layout and signature-policy hook

**Package**: a gzip-compressed tar archive with the extension `.onmplugin`:

```
plugin.json                 # manifest (schemas/plugin-manifest.schema.json)
CHECKSUMS.sha256            # "sha256  path" for every file except itself and signatures/
signatures/                 # optional detached signatures over CHECKSUMS.sha256
  <key-id>.sig
bin/linux-amd64/<exe>       # runtime.type = executable (one per platform)
bin/linux-arm64/<exe>
src/<module>/…              # runtime.type = python: plugin code
lib/…                       # runtime.type = python: vendored pure-Python dependencies
fixtures/<fixture-id>/…     # simulator fixtures (optional, used by conformance)
LICENSE
README.md
```

Archive rules: no absolute paths, no `..`, no symlinks or hard links, no device files, at most 200 MiB unpacked and at most 10,000 files. Every file must appear in `CHECKSUMS.sha256`, and no extra files are allowed.

**Host layout** (inside the `onm-server` and `onm-collector` containers; `/var/lib/onm` is a volume):

```
/var/lib/onm/plugins/<plugin-id>/<version>/   # unpacked, read-only (dirs 0555, files 0444, executables 0555)
/var/lib/onm/plugins/<plugin-id>/active       # text file containing the active version (no symlink, portable)
/var/lib/onm/plugin-tmp/<instance-id>/        # per-instance scratch, 0700, wiped on stop
/run/onm/p/<instance-id>/                     # per-instance socket dir, 0700 (tmpfs)
```

**Install flow** (admin only, audited at every step): upload or CLI `onm plugin install <file>` → unpack to a staging directory → **validate archive rules** → **validate the manifest** against the schema, plus the write-capability check → **verify checksums** → **signature policy** (below) → **compatibility** (protocol major and `min_minor`, `min_core_version`, platform) → move to `plugins/<id>/<version>/` as **INSTALLED (disabled)** → the admin enables it and grants capabilities and credential kinds → start.

**Upgrade**: the new version is installed side by side. The core switches `active` and shuts the old instance down with `reason = upgrade`, which drains its calls, then starts the new one. Rollback means switching `active` back. The core keeps the 2 most recent versions.

**Signature-policy hook** (ADR-005: off by default in v1, mandatory in M5):

```go
// internal/pluginhost/signature (core)
type Verdict string // "unsigned" | "valid" | "invalid" | "untrusted_key"

type SignatureResult struct {
    Verdict Verdict
    KeyID   string
    Signer  string
}

type SignatureVerifier interface {
    // Verify checks signatures/*.sig over CHECKSUMS.sha256 of an unpacked, checksum-verified package.
    Verify(ctx context.Context, pkgDir string, manifest Manifest) (SignatureResult, error)
}
```

| Policy (`plugins.signature_policy`) | unsigned | valid | invalid | untrusted_key |
|---|---|---|---|---|
| `off` (v1 default) | accept | accept | **reject** | accept + warn |
| `warn` | accept + warn | accept | **reject** | accept + warn |
| `enforce` (M5 default) | reject | accept | reject | reject |

A signature that is present but invalid is always rejected, because it signals tampering. The verdict is stored with the installed version and shown in the UI. The v1 verifier is a no-op that returns `unsigned`, plus checksum validation. The signature format is open question Q4.

### 3.12 Compatibility and versioning

1. **Wire major = proto package.** A breaking change requires a new package `onm.plugin.v2`. A core release supports the new major and the previous one side by side for at least **12 months or 2 core minor releases**, whichever is longer, and the launch line negotiates the major.
2. **Within v1, changes are additive only**: new fields, messages, RPCs, enum values and read capabilities (8–99), each with a **minor** bump. Fields are never renumbered, renamed, retyped or removed: they are deprecated and their numbers are `reserved`. CI enforces this with `buf breaking` (`WIRE_JSON` rules) against `main` (task card P-01).
3. **Tolerance**: both sides must ignore unknown fields. Unknown enum values map to `*_UNSPECIFIED` handling. The core drops and counts unknown `Observation.body` cases; an older core receiving a newer body type is not an error. New RPCs are called only when the negotiated minor allows them, and `UNIMPLEMENTED` from an older plugin is handled gracefully.
4. **Draft period (v0).** Until the first core release that ships a plugin (the generic SNMP plugin, planned for M2, see Q5), the protocol is `1.0-draft`. Breaking changes are allowed, each with G1 approval and a CHANGELOG note, and the minor stays 0. At that release the protocol is declared **stable at minor 1**, and from then on rules 1–3 apply. Plugins built against minor 0 are not guaranteed to work with minor ≥ 1.
5. **Manifest**: `manifest_version` (currently 1) changes only for breaking manifest changes. New optional fields are added to the schema in a core minor release. A newer core accepts every older `manifest_version` it lists as supported. An older core rejects unknown fields, because the schema uses `additionalProperties: false`, which makes version skew explicit.
6. **Plugin semver**: this is the plugin author's own version. Removing a capability or a supported device, or raising `protocol.min_minor` or `min_core_version`, is a **major** plugin bump.
7. **Canonical names** (metric catalogue, `role_hint`, `entity_class`, feature strings) are versioned with the core and are deprecated, never renamed.

### 3.13 Relationship to remote collectors (ADR-012)
Plugins always run next to the collector that serves the site: the built-in collector is "site #1", and remote `onm-collector` instances host their own plugin processes. The collector ↔ server stream (a separate spec in M5) imports `onm/plugin/v1/observation.proto` unchanged. That is why observations live in their own file and carry `site_id` and `collector_id`. Credentials for remote collectors are delivered per job over the mTLS stream and follow the same never-at-rest rule. That design is left to the collector spec.

### 3.14 SDK outlines

Both SDKs hide the lifecycle (cookie check, stdin token, socket, launch line, stdin-EOF watchdog, signal handling), the session-token interceptor, `Handshake`, `Health`, `GetTelemetry`, `Shutdown`, batching and backpressure, provenance stamping, sequence numbers, summaries, error mapping and log redaction. Plugin authors write only `Probe` and the capability readers.

**Go SDK**: module `github.com/anhtn1980/opennetmanager/sdk/go`, package `onmplugin` (assumption A4).

```go
//go:embed plugin.json
var manifest []byte

func main() {
    onmplugin.Serve(onmplugin.Options{
        Manifest:   manifest,
        Prober:     prober{},                  // Probe(ctx, *onmplugin.ProbeCall) (*onmplugin.ProbeResult, error)
        Readers: onmplugin.Readers{
            Inventory:  inventory{},           // Read(ctx, *onmplugin.Call, onmplugin.Emitter) error
            Interfaces: interfaces{},
            Neighbors:  neighbors{},
        },
        Configure: func(ctx context.Context, cfg *structpb.Struct) error { … },
    })
}
```

- `Call`: target, `Credential` (wrapped, with `.Zero()` called automatically when the call ends), options, `call_id`, and a `*slog.Logger` that is JSON to stderr, pre-tagged and redacting.
- `Emitter`: `Device()`, `Module()`, `Vlan()`, `Interface()`, `Neighbor()`, `Fdb()`, `Arp()`, `Metrics()`, `ConfigWriter()` (an `io.Writer` that chunks and hashes), `Issue(err)`, `Progress()`, and `Identifiers(...)`. Each method blocks under backpressure and returns `ctx.Err()` after a cancel.
- Errors: `onmplugin.Errorf(onmplugin.AuthFailed, "…")`, with `Retryable` and `RetryAfter` options.
- Helpers: `snmpx` (a gosnmp wrapper with GETBULK walks, rate limiting from `CollectOptions`, HC counters and ENTITY/LLDP/Q-BRIDGE table decoders), `sshx` (golang.org/x/crypto/ssh session with prompt detection, paging-off profiles, enable mode, host-key pinning and an output size limit), `httpx` (TLS pinning, retries honouring `RATE_LIMITED`) and `onmplugin/normalize` (MAC/IP formatting, IANAifType helpers, vendor-name table).
- Testing: `onmplugintest`, which runs the plugin in-process against a simulator fixture and compares the golden output (§3.16).

**Python SDK**: distribution `onm-plugin-sdk`, import `onm_plugin`, Python ≥ 3.11, `grpcio` asyncio (`grpc.aio`).

```python
from onm_plugin import Plugin, Call, Emitter, ProbeResult, errors, serve

plugin = Plugin.from_manifest("plugin.json")

@plugin.probe
async def probe(call: Call) -> ProbeResult: ...

@plugin.reader("inventory.read")
async def inventory(call: Call, emit: Emitter) -> None:
    async with call.snmp() as snmp:            # pysnmp-based, rate-limited, cancellable
        sys = await snmp.get_system()
        await emit.device(sys_name=sys.name, ...)

if __name__ == "__main__":
    serve(plugin)
```

- Same concepts as the Go SDK: `Call.credential` is cleared after the call, `emit.*` are async and respect backpressure, `errors.AuthFailed(...)`, and a logger built on `logging` with a JSON formatter and redaction.
- Helpers: `onm_plugin.snmp` (pysnmp asyncio), `onm_plugin.ssh` (asyncssh/scrapli with prompt handling; netmiko is supported through a thread executor, with the limitation that cancellation is only checked between commands), `onm_plugin.http` (httpx).
- Testing: the pytest plugin `onm_plugin.testing` (fixtures `sim_device("fixture-id")` and `assert_golden(...)`).
- Packaging: the plugin code goes in `src/` and pure-Python dependencies are vendored into `lib/`. Native wheels depend on the runtime image (Q2).

### 3.15 Conformance kit (test list)

The conformance kit is a CLI written in Go: `onm-plugin-conformance run <package.onmplugin> [--fixtures dir] [--report junit.xml]`. It launches the plugin exactly as the core does and talks to it through the real protocol, against the simulator. It produces JUnit XML and a JSON report. Passing **all MUST tests** is required for a plugin to be listed with validation `lab_tested` in the compatibility matrix, and for first-party plugins to merge.

| ID | Level | Test |
|---|---|---|
| C-PKG-01 | MUST | Archive rules hold (no absolute paths, `..`, links or unlisted files) and checksums match. |
| C-PKG-02 | MUST | `plugin.json` validates against the manifest schema. No `*.write` capability. No secret-like property in `config_schema`. |
| C-PKG-03 | MUST | An executable exists for every platform declared in `runtime.executables`. |
| C-PKG-04 | SHOULD | Every `supported_devices` entry with `lab_tested` has at least one fixture in `fixtures`. |
| C-LIFE-01 | MUST | Without the magic cookie the plugin exits with code 2 and writes a human-readable message. |
| C-LIFE-02 | MUST | With `ONM_PLUGIN_PROTOCOL_MAJORS=99` it exits with code 3. |
| C-LIFE-03 | MUST | A valid launch line arrives within 10 s, with the socket inside the socket directory and file mode `0600`. |
| C-LIFE-04 | MUST | Nothing else is written to stdout during the whole run. |
| C-LIFE-05 | MUST | `Handshake` id, version and capabilities equal the manifest, and the effective minor is negotiated correctly when the core minor is lower or higher. |
| C-LIFE-06 | MUST | `Configure` accepts a valid config and rejects an invalid one with `PluginError`, and the plugin then reports `NOT_CONFIGURED` for calls. |
| C-LIFE-07 | MUST | `Health` answers within 2 s while 100 % of the concurrency slots are busy. |
| C-LIFE-08 | MUST | `Shutdown` leads to exit code 0 within the grace period, and the socket is removed. |
| C-LIFE-09 | MUST | When stdin is closed, the plugin exits within 5 s. |
| C-LIFE-10 | MUST | After SIGKILL and a restart, the plugin works again: no stale socket or lock prevents startup. |
| C-SEC-01 | MUST | A call without, or with a wrong, `onm-session-token` is rejected with `UNAUTHENTICATED`. |
| C-SEC-02 | MUST | Canary credentials (unique random strings) never appear in stderr, telemetry, errors or observations. |
| C-SEC-03 | MUST | Canary credentials never appear in any file under the scratch directory or the package directory, or in the process's open files after the call. |
| C-SEC-04 | MUST | No file is written outside `ONM_PLUGIN_TMP_DIR` (filesystem diff of the package directory). |
| C-SEC-05 | MUST | A call for a capability that was not granted is rejected with `UNSUPPORTED_CAPABILITY`. |
| C-SEC-06 | MUST | The plugin contacts only `Target.address`. The simulator network logs every other destination as a failure. |
| C-SEC-07 | MUST | The plugin opens no listening TCP or UDP socket. |
| C-SEC-08 | MUST | A host-key or certificate mismatch fails with `HOST_KEY_MISMATCH` and the presented fingerprint is reported (SSH/HTTPS plugins). |
| C-CAP-01 | MUST | For each declared capability and each fixture, the observations match the golden file (§3.16). |
| C-CAP-02 | MUST | Every observation has valid provenance: confidence in [0, 1], `observed_at` within the window, `source_protocol` set, and core-stamped fields echoed correctly. |
| C-CAP-03 | MUST | Body types match the requested capabilities, and there are zero core-validator violations. |
| C-CAP-04 | MUST | `inventory.read` emits ADR-013 identifiers (at least one of chassis serial, base MAC or LLDP chassis ID when the fixture has them). |
| C-COL-01 | MUST | Exactly one `CollectSummary` is sent and it is the last message. Its counts equal the observations sent. |
| C-COL-02 | MUST | Batches stay within 1,000 observations and 1 MiB. Sequence numbers increase strictly. |
| C-COL-03 | MUST | Under a slow consumer the plugin's memory stays bounded (no growth beyond `max_memory_mb`) while it streams an FDB of 50k entries. |
| C-COL-04 | MUST | The deadline is respected: with a `slow_response` fault the call ends within its deadline plus 1 s. |
| C-COL-05 | MUST | Cancellation is respected: after a cancel the call ends within 5 s. |
| C-COL-06 | MUST | Concurrency: N = `max_concurrent_calls` parallel calls succeed, and call N+1 gets `RESOURCE_EXHAUSTED` when the core-side limit is bypassed. |
| C-COL-07 | MUST | `max_requests_per_second` is respected, measured at the simulator. |
| C-COL-08 | MUST | With a `truncate_table` fault the capability reports `OUTCOME_PARTIAL`, never `COMPLETE`. |
| C-COL-09 | SHOULD | `config.read` chunk hashes and `total_size` are correct, and the chunks reassemble byte-identically. |
| C-ERR-01 | MUST | The `no_response` fault leads to `TARGET_UNREACHABLE` (retryable). |
| C-ERR-02 | MUST | The `auth_fail` fault leads to `AUTH_FAILED` (not retryable) with no retry storm: at most 2 authentication attempts per call. |
| C-ERR-03 | MUST | The `malformed_output` fault leads to `PARSE_ERROR` or a `CollectIssue`, and never to a crash. |
| C-ERR-04 | MUST | The `rate_limit` fault leads to `RATE_LIMITED` with `retry_after`. |
| C-ERR-05 | MUST | Fatal errors carry a decodable `onm-error-bin` trailer. |
| C-LOG-01 | MUST | Every stderr line is valid JSON with `ts`, `level` and `msg`, plus `call_id` inside calls. |
| C-LOG-02 | SHOULD | Under normal load the plugin stays below 200 log lines per second. |
| C-TEL-01 | MUST | `GetTelemetry` returns the SDK default metrics, with valid names and at most 200 series. |
| C-COMPAT-01 | MUST | The plugin tolerates unknown fields in requests (the kit injects them). |
| C-COMPAT-02 | SHOULD | The plugin works with a core whose minor equals the plugin's `min_minor`. |

### 3.16 Device-simulator fixture format

A fixture is a directory that describes one synthetic device. The **simulator** (a test-only tool) serves it on a documentation-range address in an isolated network namespace or Docker network:

```
fixtures/<fixture-id>/
  fixture.yaml                 # descriptor, validated by schemas/simulator-fixture.schema.json
  snmp/device.snmprec          # snmpsim-compatible records: OID|TAG|VALUE
  ssh/session.yaml             # prompts, paging, command -> output file
  ssh/outputs/*.txt
  http/routes.yaml             # method, path, status, headers, body file
  http/bodies/*
  expected/<capability>.json   # golden observations (proto3 JSON mapping)
```

`fixture.yaml` example:

```yaml
fixture_version: 1
id: generic-l2-switch
description: 24-port L2 switch with LLDP, 2 VLANs, 40 FDB entries
device: { vendor: "Example", model: "EX-24", firmware: "1.2.3", sys_object_id: "1.3.6.1.4.1.32473.1.1" }
address: 192.0.2.10
endpoints:
  snmp:
    data: snmp/device.snmprec
    v2c_communities: ["test-community"]
    v3_users:
      - { username: "onm-test", security_level: auth_priv, auth_protocol: sha256,
          auth_passphrase: "test-auth-pass", priv_protocol: aes128, priv_passphrase: "test-priv-pass" }
faults:
  - { kind: slow_response, endpoint: snmp, match: "1.3.6.1.2.1.17.7.1.2.2", delay_ms: 3000 }
expected:
  interfaces.read: { file: expected/interfaces.read.json }
  fdb.read:        { file: expected/fdb.read.json, order_insensitive: true }
sanitization: { synthetic: true, derived_from: "hand-written" }
```

`ssh/session.yaml` (outline):

```yaml
banner: "Example OS 1.2.3"
prompts: { user: "sw1>", privileged: "sw1#", more: "--More--" }
enable: { command: "enable", password_prompt: "Password:" }
paging_off: ["terminal length 0"]
commands:
  "show running-config": outputs/show-running-config.txt
  "show version":        outputs/show-version.txt
unknown_command: "% Invalid input detected"
```

**Golden files** contain a JSON array of `Observation` objects in proto3 JSON mapping. Before comparison, the kit removes the core-stamped provenance fields, `observed_at`, `sequence` and any configured `ignore_fields`, then sorts by a canonical key (body type, then the natural key, for example `ref.if_index` or `mac_address`+`vlan_id`). The kit's `--update-golden` flag regenerates golden files, which must be reviewed by a person.

**Sanitization rules** (AGENTS.md: no customer network data): addresses must be in 192.0.2.0/24, 198.51.100.0/24, 203.0.113.0/24 or 2001:db8::/32 (the schema enforces this for the management address, and the kit scans all fixture files); MACs must be in 00:00:5e:00:53:xx (RFC 7042 documentation range) or locally administered; the enterprise OID used for invented vendors is `32473` (the IANA example enterprise); credentials must be test-only strings; and `sanitization.synthetic` must be `true`. A fixture derived from a real device is anonymized **before** it is committed and is reviewed by a second agent or a person.

## 4. Contracts

| Contract | File | Notes |
|---|---|---|
| Plugin gRPC service | `proto/onm/plugin/v1/plugin.proto` | `PluginService`: Handshake, Configure, Health, Probe, Collect (server-stream), GetTelemetry, Shutdown |
| Observations | `proto/onm/plugin/v1/observation.proto` | `Observation{provenance, identifiers, sequence, oneof body}`; reused by the collector protocol |
| Shared types | `proto/onm/plugin/v1/common.proto` | `ProtocolVersion`, `Capability` (100–199 reserved for writes), `Target`, `InterfaceRef`, `Credential`, `ErrorCode`, `PluginError` |
| Field option | `proto/onm/plugin/v1/options.proto` | `(onm.plugin.v1.sensitive)`, extension number 50001 |
| Launch handshake | this spec §3.1.2–3.1.3 | env vars, stdin token line, stdout launch line, exit codes |
| gRPC metadata | this spec §3.2 | `onm-session-token`, `onm-call-id`, `onm-job-id`, `onm-run-id`; trailer `onm-error-bin` |
| Manifest | `schemas/plugin-manifest.schema.json` | JSON Schema 2020-12; example in `schemas/examples/` |
| Simulator fixture | `schemas/simulator-fixture.schema.json` | descriptor for `fixture.yaml` / `fixture.json` |
| Core events (names only) | this spec | `plugin.failed`, `plugin.manifest_mismatch`, `plugin.memory_exceeded`, `plugin.protocol_violation`, `plugin.secret_leak`, `credential.used`, `credential.auth_failed`. Payloads are defined with the event model (SPEC-001). |

The database schema is not changed by this spec. The `Plugin` and `Observation` storage entities belong to SPEC-001.

## 5. Security and safety

- **Read-only guarantee.** There are no write capabilities in the enum, the range 100–199 is reserved, and writes are rejected in three places: the manifest schema, the install-time check and the `Handshake` check. Plugins receive no write request types; none exist in the proto. Enabling writes is a G2 decision (M6).
- **Authorization.** Only `admin` can install, enable, grant capabilities to, upgrade or remove a plugin (ADR-008). Each of these actions is audited (`AuditRecord` with actor, plugin ID and version, capabilities, signature verdict). `operator` can trigger jobs that use enabled plugins.
- **Credentials.** They are resolved per call, sent only over the protected local socket, marked `sensitive` for automatic redaction, never stored by the plugin, checked with canary tests (C-SEC-02/03), and each use is audited (`credential.used`). Auth failures do not trigger retry storms (C-ERR-02) to avoid account lockouts.
- **Local IPC.** The `0700` directory, the `0600` socket or pipe DACL, the per-launch session token and the `SO_PEERCRED` check stop other local processes from driving a plugin.
- **Collection scope and rate limits.** Targets come only from the core's scope allow-list (SPEC-004). `max_requests_per_second`, `max_device_sessions`, the per-device concurrency of 1 and `max_observations` bound the load on devices and on the core. `device_requests` is reported per call for auditing.
- **Supply chain.** Archive rules and checksums apply always. The signature hook is in place: `off` in v1, `warn` optional, `enforce` in M5. Invalid signatures are always rejected. The plugin package directory is read-only.
- **Denial of service by a plugin.** Bounded batches, message size, log rate and telemetry series, plus the memory watchdog, the hung-call detector and the circuit breaker.
- **Residual risks (accepted for v0, tracked in Q3).** No OS sandbox: a malicious plugin that an admin installs runs with the core user's rights inside the container, and could read the core's files and reach the network. Mitigations are admin-only installation, signature policy, audit and, later, a sandbox. This must appear in the SPEC-004 threat model.

## 6. Non-functional requirements

| Item | Target (reference host, tier S) |
|---|---|
| Launch to READY | ≤ 3 s (Go), ≤ 10 s (Python) |
| Idle RSS per plugin instance | ≤ 30 MB (Go), ≤ 80 MB (Python) |
| Observation throughput over the socket | ≥ 20,000 observations/s per instance (Go SDK, interface-sized messages) |
| Host overhead per call (excluding device time) | ≤ 5 ms p95 for a `Collect` that returns 100 observations |
| Full discovery, 300 simulated devices | ≤ 10 min with the default concurrency (generic SNMP, 32 concurrent calls) |
| Crash detection | ≤ 15 s (health interval 10 s plus 2 s deadline, or immediate on exit) |
| Plugin instances per collector | at least 10 concurrently, within the tier-S memory budget (Q2 affects Python) |
| Tier M | same protocol; scale by raising `max_concurrent_calls` and the collector count, no protocol change |

**Observability**: the metrics in §3.10, structured logs with `call_id`/`job_id`/`run_id` correlation, and plugin state visible in the UI and API.

**Retention**: plugin stderr goes into the core log (30 days, PRD §4). Install and grant audit records are kept for 1 year.

## 7. Acceptance criteria

**For this spec (G1):**
- [ ] The owner approves the lifecycle, the security model and the capability list, or requests changes.
- [x] The `.proto` files compile with `protoc`. Evidence: libprotoc 35.1 via `grpcio-tools`, see the PR body.
- [x] The manifest schema is valid JSON Schema 2020-12, the example validates, and negative cases (`config.write`, bad ID or semver, absolute or `..` path, `internet_access: true`) are rejected. Evidence: the PR body.
- [ ] The open questions Q1–Q8 have an owner decision or are explicitly deferred.

**For the implementation (task cards in §9):**
- [ ] The plugin host implements §3.1–3.5 and §3.9–3.11. Integration tests use a fake plugin that crashes, hangs, floods logs, violates provenance and leaks canary secrets; each case is detected as specified.
- [ ] `buf lint` and `buf breaking` run in CI on `proto/`.
- [ ] Go SDK and Python SDK example plugins pass every MUST test in the conformance kit.
- [ ] The generic SNMP plugin passes conformance against at least 2 fixtures and meets the 300-device / 10-minute target in the simulator.
- [ ] No write capability can be installed, granted or invoked. Negative tests exist at the schema, install, handshake and call levels.

## 8. Test plan

- **Unit**: manifest validation (schema plus the extra write check); launch-line parser (valid, malformed, outside directory, wrong major); backoff and circuit-breaker state machine (with a fake clock); the observation validator (every rule in §3.5); error mapping between the trailer and the job outcome; the log line wrapper, rate limiter and canary redaction.
- **Contract**: `buf lint`, and `buf breaking` against `main`; golden protojson round-trip of the example observations; the manifest example validated in CI.
- **Integration (host)**: a `fakeplugin` test binary built from the Go SDK with fault switches (crash at N calls, hang, ignore cancel, stdout noise, log flood, oversize batch, wrong `site_id`, write capability in the handshake, leaked canary). Each scenario asserts the state transitions, events and metrics.
- **Conformance**: the kit runs in CI against the Go and Python example plugins and the generic SNMP plugin, using the reference fixtures.
- **Simulator**: snmpsim-compatible SNMP data plus SSH and HTTP fakes. A 300-device synthetic fleet (generated fixtures) is used for the performance target.
- **Security**: canary secret scans of stderr, temp files and telemetry; a session-token bypass attempt from another local process; checks that the socket is not reachable from another UID (Linux CI).
- **Fixtures needed**: `generic-l2-switch`, `generic-router` (ARP, multiple VRFs), `lldp-mesh-3` (3 switches with neighbours), `stack-2-member` (ENTITY-MIB stack, for ADR-013), `large-fdb-50k`, `ssh-config-device` (for `config.read`), plus the fault variants. These are shared with the SPEC-002 golden fixtures where they overlap.

## 9. Work breakdown (proposed task cards)

| Card | Summary | Owns paths | Depends on |
|---|---|---|---|
| P-01 | Proto toolchain: `buf.yaml`, lint/breaking CI, Go and Python codegen into `gen/` | `buf.yaml`, `buf.gen.yaml`, `gen/**`, `.github/workflows/proto.yml` | SPEC-003 approved |
| P-02 | Plugin host: launch, launch line, handshake, configure, health, supervisor, shutdown | `internal/pluginhost/**` (except `signature/`, `validate/`) | P-01 |
| P-03 | Package install: archive rules, checksums, manifest validation, layout, upgrade and rollback, admin API hooks | `internal/pluginpkg/**` | P-01 |
| P-04 | Observation validator and provenance stamping | `internal/pluginhost/validate/**` | P-01; SPEC-001 for the hand-off types |
| P-05 | Go SDK including `snmpx`, `sshx`, `onmplugintest` | `sdk/go/**` | P-01 |
| P-06 | Python SDK including helpers and the pytest plugin | `sdk/python/**` | P-01 |
| P-07 | Conformance kit CLI and test suite (§3.15) | `tools/conformance/**` | P-05 (for the reference plugin), P-08 |
| P-08 | Device simulator (SNMP/SSH/HTTP) and reference fixtures | `tools/devsim/**`, `testdata/fixtures/**` | `schemas/simulator-fixture.schema.json` |
| P-09 | Generic SNMP plugin | `plugins/snmp-generic/**` | P-05, P-08 |
| P-10 | Signature-policy hook (no-op verifier with `off`/`warn`/`enforce`) | `internal/pluginhost/signature/**` | P-03 |

P-02, P-03, P-05, P-06 and P-08 can run in parallel once P-01 is merged.

## 10. Risks, assumptions and open questions

### Assumptions (dependent specs are being written in parallel)
- **A1 (SPEC-001).** `device_id`, `site_id`, `collector_id`, `job_id` and `run_id` are opaque strings in canonical UUID text form. If SPEC-001 chooses other key types, only the comments change; the proto keeps `string`.
- **A2 (SPEC-002).** Reconciliation consumes `Observation.identifiers` (the kinds in `Identifier.Kind`) and owns all weights and thresholds. If SPEC-002 needs more identifier kinds, they are added as enum values (additive). Neighbour remote identifiers are carried in `NeighborObservation` fields, not in `identifiers`.
- **A3 (SPEC-004).** The scope allow-list and the rate-limit policy live in the core and reach plugins only through `Target` and `CollectOptions`. The SPEC-004 threat model includes the plugin residual risks in §5.
- **A4.** The Go module path is `github.com/anhtn1980/opennetmanager`, taken from `project-manifest.json`. It is used in `go_package` and must be confirmed when the Go module is created.
- **A5.** Availability (ICMP/TCP), syslog and traps are core functions in v1, not plugin capabilities.

### Open questions (owner decision requested)
| # | Question | Options | Recommendation |
|---|---|---|---|
| Q1 | Proto toolchain in CI | `buf` (lint + breaking + generate) / plain `protoc` | **buf**: breaking-change detection is the main way to enforce §3.12. |
| Q2 | Python plugin runtime | (a) ship CPython 3.12 in the `onm-server` image, about +50 MB; (b) a separate `onm-server-python` image variant; (c) Python plugins only as PyInstaller executables | **(a)** for M4, because P3 partners mostly write Python. Revisit if image size becomes a problem. |
| Q3 | Plugin sandboxing | same UID (v0) / separate UID / seccomp + Landlock / network namespace with egress filter | v0 uses the same UID and documents the residual risk; **separate UID + Landlock + egress filter** become an M5 item together with mandatory signatures. |
| Q4 | Signature format (for M5) | minisign/Ed25519 detached over `CHECKSUMS.sha256` / Sigstore cosign | **Ed25519 detached**: works offline, no transparency-log dependency for LAN-only installs. |
| Q5 | Is generic SNMP a plugin from M2 (dogfooding the protocol) or built into the core until M4? | plugin from M2 / built-in | **Plugin from M2**: it proves the protocol early, and stability (minor 1) is declared at that release. The cost: the plugin host (P-02/P-03/P-05) moves into M2. |
| Q6 | Reusing device sessions and SNMPv3 localized keys across calls | forbidden in v0 / allowed in memory with a TTL | **Forbidden in v0**. Measure under 1-minute polling; if the cost is significant, add a minor-version feature with an in-memory, TTL-bounded cache. |
| Q7 | Who redacts configs | core / plugin / both | **Core** (one implementation); plugins may only normalize volatile lines. |
| Q8 | Default per-device concurrency | 1 across all plugins / per plugin | **1 across all plugins**, configurable per device or profile: small SMB devices are fragile. |

### Risks
- **R1 — The protocol is fixed before any implementation exists.** This is mitigated by the draft period (§3.12 rule 4) and by Q5 dogfooding in M2.
- **R2 — Python SDK cancellation with synchronous libraries (netmiko).** This is mitigated by preferring asyncssh/scrapli and documenting the limitation; C-COL-05 catches non-compliant plugins.
- **R3 — Vendor table and metric-catalogue drift between plugins.** This is mitigated by shared normalization helpers in the SDKs and by core validation.
- **R4 — Windows named-pipe path is untested** (PRD: Windows is for lab use only). Conformance in CI runs on Linux. Windows support is best-effort until a Windows CI runner exists.
