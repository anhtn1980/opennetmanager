# System Design

## Main flow
1. Operator defines an authorized discovery scope.
2. Scheduler creates bounded discovery jobs.
3. Discovery workers invoke core probes and enabled plugins.
4. Results are normalized into Device, Interface, IPAddress and Assignment records.
5. Inventory reconciles observations with existing records and stores provenance.
6. Monitoring jobs collect supported read-only signals.
7. API serves inventory, status and topology to the UI.

## Reliability
Jobs must be bounded, retryable and idempotent where possible. Apply rate limits and timeouts per target and plugin. Preserve partial results and report collection errors rather than silently dropping them.

## Extensibility
Plugins declare identity, version, supported capabilities, supported device families, required permissions and compatibility constraints. Plugin failures must be isolated from the core.

## Security boundary
Discovery is restricted to operator-authorized scopes. Credentials are handled by a dedicated secret facility and never stored in plaintext configuration or logs.

## Open design decisions
Resolved in ADR-002…ADR-009 (2026-12-02); see `DESIGN_REVIEW_2026-12.md` for the post-review architecture.
