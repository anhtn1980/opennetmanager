# API Specification (M0 Draft)

The API is a proposed contract, not an implemented service. Use versioned routes under `/api/v1`. ADR-007 (proposed) makes `api/openapi.yaml` the source of truth (SPEC-005).

## Resource groups
- `GET /health` — service health.
- `GET /api/v1/devices` and `GET /api/v1/devices/{id}` — device inventory.
- `GET /api/v1/devices/{id}/interfaces` — interfaces.
- `GET /api/v1/ip-addresses` — address inventory.
- `POST /api/v1/discovery-jobs` — request a bounded, authorized read-only discovery job.
- `GET /api/v1/discovery-jobs/{id}` — job state and summary.
- `GET /api/v1/plugins` — installed plugin metadata and health.
- `GET /api/v1/topology` — topology graph and evidence.

## Conventions
JSON request/response bodies, opaque IDs, pagination, filtering, UTC timestamps, structured error codes and correlation IDs. Validate discovery scope and caller authorization server-side.

## Security
Authenticated API access, role-based authorization, rate limiting, input validation and audit events for operator actions. No write-to-device endpoint is in M0.
