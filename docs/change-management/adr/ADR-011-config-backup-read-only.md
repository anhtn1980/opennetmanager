# ADR-011: Read-only configuration backup is in scope

- **Status:** Accepted (owner delegated the choice to the agent on 2026-12-02)
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
Config backup and diff is one of the most requested features from SMB admins and integrators. It only reads from devices, so it is compatible with D-003.

## Decision
Config backup is part of milestone M4, implemented through plugins with the `config.read` capability (SSH or vendor API). Snapshots are versioned and deduplicated by hash. A diff is shown between versions, and an event is raised on change. Known secret patterns (passwords, keys, SNMP communities) are redacted by default. Unredacted storage is an admin opt-in and is encrypted at rest. Restoring a config to a device is a write, so it is excluded until M6.

## Consequences
The plugin SDK must support SSH sessions with prompt handling. Snapshot storage counts towards disk sizing (about 90 versions per device).
