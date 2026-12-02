# Plugin Architecture

## Principle
The core defines stable, vendor-neutral contracts. Plugins implement protocol/vendor-specific discovery and telemetry without coupling the domain model to a vendor SDK.

## Plugin manifest
Each plugin should declare: plugin ID, display name, semantic version, API compatibility range, vendor/protocol, capabilities, supported models/firmware, permissions, configuration schema and health status.

## Lifecycle
Discover -> validate manifest/signature policy -> resolve compatibility -> configure secrets/permissions -> enable -> health-check -> execute -> disable/uninstall.

## Contract expectations
- Explicit capability declarations.
- Timeouts, bounded concurrency and cancellation.
- Structured errors and health reporting.
- Normalized outputs with source/provenance metadata.
- No direct database schema ownership.
- Versioned compatibility and migration policy.

## Initial adapter candidates
Generic SNMP first, followed by selected vendor APIs after model/firmware validation. Do not claim broad vendor support based only on brand-level compatibility.

## Safety
M0 plugins are read-only. Future write-capable capabilities must be separately permissioned and gated by human approval, audit, precondition checks, post-change verification and rollback design.
