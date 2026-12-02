# Security Architecture

## Trust boundaries
Operator browser, API, application services, plugin runtime, database, secret store, managed network and optional cloud services are separate trust zones.

## Required controls
- Authentication and role-based authorization.
- Least-privilege service and plugin permissions.
- Secrets held in an external or dedicated encrypted secret store.
- TLS for remote connections and authenticated service communication.
- Audit trails for administrative actions.
- Input validation, bounded discovery and rate limiting.
- Dependency review, signed/reproducible release artifacts where feasible.
- Data retention and export controls.

## Device access
M0 is read-only. Discovery scopes must be explicitly authorized. Future configuration changes require human approval, an auditable change plan, verification and rollback strategy.

## Privacy
Avoid collecting payloads or personal data unless essential. Redact secrets and sensitive network details from logs, issues and telemetry.
