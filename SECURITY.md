# Security Policy

## Scope
OpenNetManager is intended for trusted network-administration environments. Security-sensitive behavior must be designed before implementation.

## Reporting
Do not publish credentials, private topology, or exploitable details in public issues. Report suspected vulnerabilities privately to the repository owner through GitHub's available private reporting channel.

## Baseline requirements
- Least-privilege credentials and role-based access.
- Secret storage outside source control and redaction in logs.
- Authentication and authorization for APIs.
- Auditable operator actions.
- Explicit approval for future device write operations.
- Dependency and build integrity checks before release.

M0 is a documentation foundation; these statements are requirements, not claims that controls are already implemented.
