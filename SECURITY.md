# Security Policy

## Scope
OpenNetManager is intended for trusted network-administration environments. Security-sensitive behavior must be designed before implementation.

## Supported versions
OpenNetManager has no release yet. Only the latest commit on `main` receives security fixes; no other branch or snapshot is supported.

## Reporting
Do not publish credentials, private topology, or exploitable details in public issues. Report suspected vulnerabilities privately through GitHub private vulnerability reporting: open the repository's **Security** tab and choose **Report a vulnerability** (<https://github.com/anhtn1980/opennetmanager/security/advisories/new>). If that option is not available, contact the repository owner privately and do not include details in an issue or pull request.

## Baseline requirements
- Least-privilege credentials and role-based access.
- Secret storage outside source control and redaction in logs.
- Authentication and authorization for APIs.
- Auditable operator actions.
- Explicit approval for future device write operations.
- Dependency and build integrity checks before release.

M0 is a documentation foundation; these statements are requirements, not claims that controls are already implemented.
