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
