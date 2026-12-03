# ADR-018: How the maintenance role manages partitions

- **Status:** Accepted
- **Date:** 2026-12-03
- **Decision owner:** Project owner

## Context
SPEC-001 §4.18 gives `onm_maint` the duty to create and drop partitions but names no mechanism. CARD-M1-04 (PR #67) raised three options: **A** grant `CREATE` on schema `onm` and hand each partitioned parent to `onm_maint`; **B** make `onm_maint` a member of `onm_owner`; **C** `SECURITY DEFINER` functions owned by `onm_owner`.

## Decision
Option **A** for M1, as implemented in migration `0001`.
- `onm_maint` has `CREATE` on `onm`; each migration that creates a partitioned parent runs `ALTER TABLE ... OWNER TO onm_maint`; `onm_owner` is a member of `onm_maint`.
- `onm_maint` has default `SELECT` only. A table purged by `DELETE` grants it in its own migration.

## Consequences
- `onm_maint` fully controls the parents it owns, including `audit_record`: it could drop or truncate it, add triggers or grant `UPDATE`/`DELETE` back to `onm_app`. Only the audit hash chain and anchors (SEC-042) reveal tampering. **Treat the maintenance DSN as highly privileged.**
- Option C is reconsidered in M5 hardening.
- `0001` is merged and cannot be edited; corrections need a new migration.
- The migration runner refuses, in production, a binary that lacks an applied migration, so a plain downgrade is not possible.

## Follow-up notes for task cards
- **CARD-M1-46:** make `onm_owner` the database owner (otherwise the `PUBLIC TEMPORARY` revoke only warns and `NewAppPool` does not detect it); create the roles with logins and `GRANT onm_maint TO onm_owner`; the app DSN must not use `options`/`PGOPTIONS`.
- **CARD-M1-22:** revoke `UPDATE, DELETE, TRUNCATE` on the audit parent from `onm_app`; test that partition names cannot be updated or deleted by `onm_app`; create audit partitions only on the maintenance pool; grant sequence usage if the anchor is written there.
- **CARD-M1-12 / 22 / 24:** one `OWNER TO onm_maint` line per partitioned parent.
- **CARD-M1-14 / 15:** revoke `onm_readonly` access to password, token, session-hash and ciphertext columns; amend the `setting` snapshot (`make db-schema-snapshot TABLE=setting AMEND=app_user`).
- **CARD-M1-14 / 20 / 23:** grant `DELETE` to `onm_maint` on retention tables.
- **CARD-M1-47:** document the production downgrade refusal.
- Full text: description and review comments of PR #67.
