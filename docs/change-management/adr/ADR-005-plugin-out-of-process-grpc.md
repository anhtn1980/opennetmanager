# ADR-005: Plugin runtime — out-of-process plugins over gRPC

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
The ecosystem depends on third parties (integrators, distributors) writing vendor plugins. Plugins must not crash the core, must be versioned, and should be writable in Python, where most network-automation libraries live.

## Options considered
| Option | Isolation | Languages | Notes |
|---|---|---|---|
| In-process Go plugins (`plugin` pkg) | None | Go only | Fragile ABI, no Windows |
| Embedded scripting (Lua/Starlark) | Medium | Script only | Cannot reuse netmiko/vendor SDKs |
| WASM | High | Several | Network I/O from WASM is still immature |
| **Separate process + gRPC (go-plugin style)** | High | Any | Proven model (HashiCorp); small IPC overhead |

## Decision
Plugins are separate executables that the core launches and supervises. They communicate over gRPC on a local Unix socket or named pipe, using a versioned protocol (`onm.plugin.v1`). Each plugin ships a manifest (ID, semver, protocol range, capabilities, supported models/firmware, required permissions and a config JSON schema). The core provides credentials per call (never at rest in the plugin), applies timeouts and concurrency limits, restarts crashed plugins with backoff, and validates all output against canonical schemas. We provide **Go and Python SDKs**, a **conformance test kit** and a **device simulator fixture format**. Signature verification is a policy hook in v1 (off by default) and becomes mandatory in M5.

## Consequences
Plugins cannot write to the database; they return normalized observations. Each capability (for example `inventory.read`, `config.read`, later `config.write`) is permissioned separately, and `*.write` capabilities are rejected until M6.

## Follow-up actions
Plugin protocol v0 `.proto` and manifest schema (M0.5-05).

## Amendment 2026-12-02 (ADR-015, decision A)
- SNMP discovery and polling are built into the core until M4. The plugin host and SDKs land in M4.
- Plugins run in a separate `onm-plugins` container under their own non-root UID, launched by `onm-plugin-runner`. The container has no capabilities, a scrubbed environment and no network route to PostgreSQL.
- The gRPC socket is on a shared volume: directories 2750, sockets 0660, group `onm-ipc` (core UID only). Calls also require a per-start session token and pass a peer-UID check (SPEC-003 §3.2).
- New capability `clients.read`, used by controller plugins. Observations carry `subject` and `party` (SPEC-003).
- Signature format: Ed25519 detached signatures over `CHECKSUMS.sha256`, mandatory in M5. Unsigned plugins after M5 run only with an audited per-plugin admin override.
