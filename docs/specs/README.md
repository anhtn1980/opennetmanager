# Specifications

Specs follow [SPEC_TEMPLATE.md](../development/SPEC_TEMPLATE.md) and pass gate G1 before implementation (see [AGENT_WORKFLOW.md](../development/AGENT_WORKFLOW.md)).

| Spec | Title | Status |
|---|---|---|
| [SPEC-001](SPEC-001-data-model-v2.md) | Data model v2 (PostgreSQL) | Approved 2026-12-02 |
| [SPEC-002](SPEC-002-identity-reconciliation.md) | Device identity reconciliation + [golden fixtures](fixtures/identity/README.md) | Approved 2026-12-02 |
| [SPEC-003](SPEC-003-plugin-protocol-v0.md) | Plugin protocol v0 (`proto/onm/plugin/v1`, `schemas/`) | Approved 2026-12-02 |
| [SPEC-004](SPEC-004-threat-model.md) | Threat model and security requirements (SEC-xxx) | Approved 2026-12-02 |
| [SPEC-005](SPEC-005-openapi-v0.md) | OpenAPI v0 (`api/openapi.yaml`, `api/.spectral.yaml`) | Approved 2026-12-02 |

Cross-spec decisions: [ADR-015](../change-management/adr/ADR-015-m0-5-spec-decisions.md).
