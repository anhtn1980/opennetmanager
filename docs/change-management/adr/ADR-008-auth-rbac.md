# ADR-008: Authentication and authorization

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Decision
Local user accounts with Argon2id password hashes, server-side sessions in HTTP-only cookies for the UI, and scoped API tokens for automation. TOTP MFA is optional from M3. OIDC login (for example Entra ID or Google Workspace) is optional and arrives in M3–M4.
RBAC roles: **viewer** (read), **operator** (run discovery, acknowledge alerts, trigger backups), **admin** (users, credentials, plugins, settings). Permission checks live in the application layer, not the UI. Every administrative action and every credential access produces an `AuditRecord`.
Device credentials are stored in an encrypted vault table using an envelope key derived from a master key that is kept outside the database (a file or environment variable, with KMS optional later). Secrets are never returned by the API.

## Consequences
Backup must include the master key, stored separately from the database dump. Restore procedures document this.

## Amendment 2026-12-02 (ADR-015, decisions B, E, F)
- **Master key:** loaded from a file or Docker secret only (mode 0400). The server refuses to start if the file is missing or readable by group/world. Environment-variable loading is for development only and logs a startup warning (SPEC-004 SEC-013).
- **Permissions:** `identity.review` (accept/reject candidates) goes to operator and admin. Split, undo, pin and ambiguity changes are admin-only. A new `export` permission goes to operator and admin by default and can be assigned to viewers.
- **MFA:** once TOTP exists (M3), it is mandatory by default for the admin role, with recovery codes.
- **Audit:** hash-chained from M1, with anchor records before retention drops (SPEC-001 §4.3, SPEC-004 SEC-042).
