# ADR-023: Delegate approval and merge for all G1 pull requests

- **Status:** Accepted by the project owner
- **Date:** 2026-12-11
- **Decision owner:** Project owner

## Context

ADR-020 delegated a limited set of G1 merges. Changes such as PR #105, which implements an approved settings decision affecting session timeouts, still required a separate owner approval. The owner asked to remove repeated G1 approvals.

## Options considered

- Retain the ADR-020 exceptions and request direct approval in reserved areas.
- Extend delegation only to implementations of owner-approved ADRs.
- Extend delegation to all G1 while retaining independent review and CI. The owner selected this option.

## Decision

The owner selected standing delegation for all G1 pull requests in the coordinating chat on 2026-12-11. This supersedes ADR-020. The coordinating session may approve and merge these pull requests within the authorized work scope when every CI check has succeeded and an independent Reviewer has approved the exact commit to be merged. This applies to G1 changes in authentication, authorization, migrations, specifications, and the other areas previously reserved in ADR-020.

The owner retains G2 decisions and may hold an individual pull request or revoke the delegation. Scheduled and interactive work both use the same checks and report delegated merges.

## Consequences

The owner receives reports of delegated merges and can intervene by placing a hold before a merge. Changes to session behavior, database schemas and other previously reserved G1 areas can merge without the owner seeing each PR first. Independent review and exact-head CI remain merge conditions.