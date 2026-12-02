# ADR-014: Agent-driven delivery workflow with approval gates

- **Status:** Proposed (owner to confirm the gate matrix)
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
The owner wants this flow: the agent proposes a detailed standard design, an engineer approves when needed, multiple agents implement in parallel, and the agents report back to the engineer.

## Decision
Adopt the pipeline, roles, gate matrix (G0/G1/G2), task-card format, file-ownership rules and reporting cadence defined in `docs/development/AGENT_WORKFLOW.md`. In short: material decisions (ADR, API or plugin contract, DB schema, security, new dependency licenses, anything touching device writes) need explicit owner approval (G1). Releases, license changes and enabling writes always need the owner (G2). Work inside an approved spec runs without approval (G0) but must pass CI and review.

## Consequences
Parallel work depends on contracts (OpenAPI, plugin proto, schema) being approved first. Every merged PR must reference a task card and carry test evidence.
