# ADR-007: API — contract-first OpenAPI 3.1, REST plus SSE

- **Status:** Proposed (requires owner approval at gate G1)
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
Several agents will build the server, the UI and tests in parallel. They need a shared, machine-checkable contract.

## Decision
`api/openapi.yaml` (OpenAPI 3.1) is the source of truth. Server stubs and the TypeScript client are generated from it, and CI fails if the generated code drifts. Routes live under `/api/v1`. Pagination is cursor-based. Errors use RFC 9457 problem+json. Every response carries a correlation ID. Realtime events (job progress, alerts, device state) use Server-Sent Events at `/api/v1/stream`. A breaking change requires a new API version and approval at gate G1.

## Consequences
Contract changes are reviewed before implementation. The mock server lets UI work start before the backend exists.
