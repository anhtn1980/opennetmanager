# ADR-010: License — Apache-2.0

- **Status:** Accepted (owner delegated the choice to the agent on 2026-12-02)
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
Target users include system integrators and device distributors who will deploy, extend and possibly bundle the product, and who will write plugins.

## Options considered
| License | Pros | Cons |
|---|---|---|
| **Apache-2.0** | Permissive, explicit patent grant, friendly to integrators and partners, standard in the Go/cloud ecosystem | Others may fork and close their changes |
| MIT | Simplest | No patent grant |
| AGPL-3.0 | Protects against closed SaaS forks | Deters integrators, distributors and partner plugins, the very users we target |
| MPL-2.0 | File-level copyleft | Less familiar to SMB partners |

## Decision
Apache-2.0 for the whole repository (core, SDKs and official plugins). Contributions are accepted under the DCO (`Signed-off-by`), with no CLA. Third-party plugins may use any license.

## Consequences
Before the repository is made public or external contributions are accepted: add the official `LICENSE` text and a `NOTICE` file, and check dependency licenses in CI (allow-list of permissive licenses; GPL dependencies only after review).

## Follow-up actions
Add the `LICENSE` file using the official text from apache.org (NEXT_ACTIONS). Add a license-check job to CI (M1).
