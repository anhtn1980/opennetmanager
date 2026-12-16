# OpenNetManager

OpenNetManager is a local-first, hybrid-capable, multi-vendor network management platform.

## Project principles
- **Local-first:** core discovery, inventory and monitoring can run inside a LAN without Internet access.
- **Plugin-first:** vendor-specific integrations stay behind versioned adapters and a stable core contract.
- **Read-only M0:** initial releases discover, inventory and observe; configuration changes are out of scope.
- **Human approval:** future write operations require explicit approval, audit records, verification and rollback planning.
- **Agent-friendly:** GitHub is the source of truth for specifications, decisions, tasks, tests and handovers.

## Start here
1. Read [AGENTS.md](AGENTS.md).
2. Read [Project Charter](docs/project-management/PROJECT_CHARTER.md).
3. Read [Architecture](docs/architecture/ARCHITECTURE.md) and [System Design](docs/architecture/SYSTEM_DESIGN.md).
4. Review [Current Status](docs/project-management/CURRENT_STATUS.md), [Next Actions](docs/project-management/NEXT_ACTIONS.md), and [Backlog](docs/project-management/BACKLOG.md).

## Documentation map
- `docs/architecture/`: architecture, deployment, API, data model, plugins and security.
- `docs/project-management/`: charter, roadmap, status, backlog and next actions.
- `docs/knowledge/`: project Q&A and durable answers.
- `docs/handover/`: agent and session handover records.
- `docs/change-management/`: changelog and architecture decision records.
- `docs/development/`: coding, testing and completion standards.

## Current phase
M1 — first runnable foundation, in progress (29 of 50 cards merged as of 2026-12-17). Target users: SMB/office IT, system integrators and device distributors, starting with one site. Stack: Go, PostgreSQL, React + TypeScript, out-of-process gRPC plugins, Docker Compose. See the [Design Review](docs/architecture/DESIGN_REVIEW_2026-12.md), [PRD](docs/product/PRODUCT_REQUIREMENTS.md), [Roadmap](docs/project-management/ROADMAP.md) and [Agent Workflow](docs/development/AGENT_WORKFLOW.md). CI runs on every pull request. The server binary, database migrations, authentication services and UI shell exist; API handlers, first-run setup and the Compose deployment are still in progress, and no vendor integration exists yet. Status: [CURRENT_STATUS.md](docs/project-management/CURRENT_STATUS.md).

## License
Licensed under the [Apache License 2.0](LICENSE) ([ADR-010](docs/change-management/adr/ADR-010-license-apache-2.md)). See [NOTICE](NOTICE) and [LICENSE-STATUS.md](LICENSE-STATUS.md).
