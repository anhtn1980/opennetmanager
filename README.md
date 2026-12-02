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

## Initial scope
M0 establishes the product and engineering foundation. It does not claim that a working application, CI pipeline, or vendor integration already exists.

## License
See [LICENSE-STATUS.md](LICENSE-STATUS.md). A license has not yet been selected.
