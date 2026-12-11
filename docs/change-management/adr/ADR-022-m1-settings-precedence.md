# ADR-022: Precedence for session and update-check settings

- **Status:** Proposed
- **Date:** 2026-12-11
- **Decision owner:** Project owner

## Context

CARD-M1-09 supplies file and environment configuration for session idle timeout, session absolute timeout and update checks. CARD-M1-16 also registers writable database settings for these controls. CARD-M1-25 and CARD-M1-30 need a common rule for what the server and settings API present when those sources differ. Update checks must remain off by default (SEC-064).

## Options considered

| Option | Effect |
|---|---|
| Stored value wins, configured value is the fallback | An audited setting edit takes effect. Preconfigured installations retain their initial values without seeding rows. |
| Configuration wins | Deployment values take precedence even after an administrator edits the corresponding setting. The API would need to indicate which edits can take effect. |
| Settings always win | The service uses its built-in defaults until an administrator writes a row. Deployment values for the three existing keys stop affecting behavior. |

## Proposed decision

Use an existing, validated database setting when its row is present. Otherwise use the resolved deployment configuration, which already applies its file, environment and built-in precedence.

| Stored setting | Configuration fallback | Built-in default |
|---|---|---|
| `auth.session.idle_minutes` | `session.idle_timeout`, in whole minutes | 30 minutes |
| `auth.session.absolute_hours` | `session.absolute_timeout`, in whole hours | 12 hours |
| `telemetry.update_check` | `telemetry.update_check` | Off |

The same service supplies effective values to internal callers and the settings API. The effective fallback is the value and default exposed for an absent row, with no update actor or timestamp. Startup supplies the three typed defaults without creating a database row or audit event. Existing settings write and audit behavior applies to explicit changes. A stored `false` or a stored value equal to the built-in default still takes precedence. Invalid stored values and read failures remain errors. Update checks require an effective `true`, so an error keeps them off.

The session service checks both timers independently. When the two values come from different sources, the absolute timeout still caps the session. The configured pair keeps existing startup validation.

## Consequences

An administrator can see the same effective value exposed to the server. Configuration changes affect an absent setting row on restart, while an existing row continues to win. There is no migration or OpenAPI schema change.

## Follow-up actions

- Assign a small CARD-M1-16 follow-up to expose validated per-instance defaults for these three keys without mutating the shared settings registry. Cover explicit stored values, including false, failed reads, and independent service instances.
- CARD-M1-30 supplies the resolved configuration defaults when constructing the settings service. CARD-M1-25 reads effective session settings through its existing interface.
