# Hybrid Deployment

## Default: local-first
Core services, database, discovery workers and UI run within the customer's trusted network. Essential LAN workflows must continue without Internet access.

## Optional cloud services
Cloud may provide remote access gateways, synchronization, update distribution or fleet-level reporting. These are optional extensions, not dependencies for local discovery.

## Connectivity model
Use outbound, authenticated connections where possible. Define explicit sync direction, conflict resolution, data minimization and offline behavior before enabling synchronization.

## Deployment profiles
- **Lab:** single host for development and evaluation.
- **Site:** local services for one network/site.
- **Hybrid:** site-local core plus optional cloud-connected services.

## Operations
Document backup/restore, upgrade/rollback, health checks, certificate rotation and offline update procedures before production use.
