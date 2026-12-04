# CARD-M1-15: Credential vault: envelope encryption, master-key loader, migration 0005

- **Spec:** SPEC-001 §9 CARD-M1-DB-06; SPEC-004 §9 SEC-C3
- **Gate:** G1
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-15-vault`
- **Depends on:** [CARD-M1-14](CARD-M1-14-db-auth.md), [CARD-M1-30](CARD-M1-30-app-wiring.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 5
- **Labels:** `gate:G1` `milestone:M1` `wave:5` `area:security` `size:M`

## Goal
Store secrets envelope-encrypted with a master key held outside the database, and make the server refuse to start without a valid key file.

## Owned paths (may modify only these)
- `internal/platform/db/migrations/0005_vault_init.sql`
- `internal/platform/db/schema/vault_entry.json`
- `internal/vault/`
- `cmd/onm-server/cmd_vault.go`
- `internal/app/startup_vault.go`
- `docs/change-management/unreleased/CARD-M1-15.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §4.4 (`vault_entry`, AAD = id ‖ purpose ‖ version), §5, §7 AC-7, AC-12
- SPEC-004 SEC-012, SEC-013, SEC-014, SEC-015, SEC-023, SPEC-004 §8 (crypto unit tests), §10.2 Q1
- ADR-008 and its 2026-12-02 amendment
- ADR-015 E

## Acceptance criteria
- [ ] `0005` creates `vault_entry` as in SPEC-001 §4.4 and adds the FK `app_user.mfa_vault_entry_id → vault_entry` (SPEC-001 requires it).
- [ ] Envelope encryption: 256-bit master key → KEK via HKDF-SHA-256 (`kek_id` recorded) → random DEK per secret → AEAD (AES-256-GCM or XChaCha20-Poly1305) with AAD = `id ‖ purpose ‖ version`; only the Go standard library or `golang.org/x/crypto`; no custom primitives (SEC-012).
- [ ] API: `Store(ctx, purpose, plaintext) (id)`, `Open(ctx, id, purpose)`, `Rotate`, `Delete`; every `Open` calls an `AuditSink` interface (defined in the vault package, bound by wiring to the audit writer; actions `credential.read` / `credential.use`); plaintext buffers are zeroed best effort.
- [ ] Master key loaded from a file (Docker secret): the server refuses to start when the file is missing, empty, shorter than 32 bytes, or group/world-readable (mode must be 0400 or 0600, owned by the service user); environment source only when `env=dev`, with a warning on every start (SEC-013).
- [ ] Start-up hook `internal/app/startup_vault.go` registers the key check with the wiring registry (CARD-M1-30). `onm-server vault verify` decrypts every vault entry and reports counts, so the restore runbook can prove the key matches (OQ-M1-09 covers the empty-vault limitation).
- [ ] Tests: round-trip; AAD mismatch fails (ciphertext moved to another row); wrong KEK fails; key-file permission matrix; `key_id` re-wrap re-encrypts DEKs without touching ciphertext; secret-leak test creating SNMPv3, SSH and webhook-style secrets then grepping a full `pg_dump --data-only` for the plaintext, zero matches (AC-7, using `test/canary`).
- [ ] Decrypt overhead <= 1 ms per secret on the reference host (benchmark recorded in the PR).
- [ ] `go test -tags integration ./internal/vault/...`. PR cites SEC-012…014, SEC-023 and is labelled `gate:G1`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-15.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).
- [ ] PR is labelled `gate:G1`, has a one-paragraph summary, the decision needed, and cites the SEC-NNN items it implements or affects (SEC-088).

## SEC items implemented or affected
- SEC-012
- SEC-013
- SEC-014
- SEC-023

## Out of scope
- Key rotation tooling and master-key operations UI (M5; only the `key_id` design is M1).
- Credential profiles and their API (M2).
- MFA secrets (M3).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [ADR-018](../../../change-management/adr/ADR-018-maintenance-role-partitions.md): revoke `onm_readonly` access to password, token, session-hash and ciphertext columns.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
