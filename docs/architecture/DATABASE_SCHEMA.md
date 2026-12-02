# Database Schema (Logical)

This is the M0 logical model. PostgreSQL was selected in ADR-003; missing entities are listed in Design Review finding F4 and will be specified in SPEC-001 (data model v2).

## Entities
- **Device:** stable identity, display name, vendor/model hints, serial/fingerprint where available, lifecycle state, site/location and timestamps.
- **Interface:** belongs to a device; interface key/name, type, MAC, admin/operational state and source.
- **IPAddress:** normalized address, family, prefix and scope.
- **AddressAssignment:** links an IP address to an interface with valid-from/to and observation provenance.
- **Site:** logical grouping and metadata.
- **CredentialReference:** opaque reference to an external secret store; never the secret itself.
- **Plugin:** manifest, version, enabled state, health and compatibility metadata.
- **Observation:** timestamped source evidence from discovery or monitoring.
- **MetricSample:** time-series measurement with unit, labels and source.
- **Event:** normalized event/alarm with severity, timestamps and acknowledgement state.
- **TopologyLink:** endpoints, relationship type, confidence, evidence and observation time.
- **AuditRecord:** actor, action, target, outcome, timestamp and correlation ID.

## Key rules
A device can have many interfaces; an interface can have multiple IP assignments over time. Do not use IP address as the device primary key. Preserve provenance and confidence for inferred relationships. Secrets are stored outside this schema.

## Future considerations
Indexes for address lookup, device identity and time-series queries; retention policies; soft deletion; tenant/site boundaries; migration strategy.
