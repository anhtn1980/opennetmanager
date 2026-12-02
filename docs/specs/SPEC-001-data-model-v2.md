# SPEC-001: Data model v2

- **Status:** In review (G1)
- **Author (role):** Architect agent
- **Approver:** Owner/engineer (G1: DB schema contract)
- **Related ADRs / PRD sections:** ADR-001 (scale tiers), ADR-003 (PostgreSQL, partitioned metrics, `MetricStore`), ADR-004 (job queue on Postgres), ADR-005 (plugins return observations), ADR-008 (auth, RBAC, vault, audit), ADR-011 (config backup), ADR-012 (site/collector on every observation), ADR-013 (identity reconciliation); PRD §3 (scale), §4 (cadence and retention), §5 (capability map), §6 (NFRs); Design Review 2026-12 finding **F4**; QA-004 (device ≠ IP), QA-006 (topology confidence).
- **Milestone:** M0.5-03 (spec). Implemented in M1 (platform tables) and M2 (inventory, discovery, topology); M3/M4 tables are specified here and implemented in their milestones.
- **Supersedes:** the logical model in [`DATABASE_SCHEMA.md`](../architecture/DATABASE_SCHEMA.md) (to be replaced by a pointer to this spec once approved).

---

## 1. Problem and goal

The M0 logical model lists 12 entities at the level of principles. Design Review F4 found it lacks discovery scopes, jobs, credentials, capabilities, VLAN, FDB/ARP, LLDP/CDP neighbours, endpoints, config snapshots, alerting and notification, and has no split between relational and time-series storage. Without a concrete schema, M1/M2 implementer agents would invent tables independently and drift.

**Goal:** one authoritative PostgreSQL 16+ data model that:

1. Names every v1 entity with columns, types, keys, constraints and the indexes that serve the main queries.
2. Separates **current state** (what the network looks like now), **evidence** (immutable observations), **history** (what changed and why) and **time series** (metrics, behind `MetricStore`).
3. Carries `site_id` / `collector_id` on everything that is observed (ADR-012), so multi-site in M5 needs no re-modelling.
4. Fits the tier-S reference host (100 GB SSD) with the PRD retention defaults, and tier M (250 GB) with headroom (§6.3).

**Measurable outcome:** M1/M2 cards can create migrations directly from §4 without further design questions; the tier-S disk estimate is ≤ 50 % of the reference disk.

## 2. Scope

### In scope
- All relational entities for M1–M5 (platform, auth, vault, sites/collectors, discovery, jobs, inventory, identity, L2/L3 sightings, endpoints, topology, plugins/capabilities, config backup, events, alerting, notification, audit).
- The time-series/metric tables, partitioning, rollups, retention and the `MetricStore` interface boundary.
- Provenance and history approach, soft-delete rules, naming and migration conventions, DB roles.
- Disk-size estimate for tier S and tier M.

### Out of scope
- The reconciler algorithm, weights and thresholds (SPEC-002). This spec only gives it storage.
- Plugin wire messages and the manifest schema (SPEC-003). This spec stores what they deliver.
- Threat model and crypto parameter choices (SPEC-004). This spec defines the vault *storage* shape.
- The OpenAPI resource shapes (SPEC-005). API DTOs may differ from table shapes.
- M6 change-management tables (change plans, approvals, apply runs). Device writes stay out of scope until M6 (G2).
- Multi-tenant isolation within one instance (PRD §7).

## 3. Design

### 3.1 Storage layers

```
                 plugins / built-in collectors (per site, per collector)
                                   │ normalized output (SPEC-003)
                                   ▼
 ┌──────────────────────────── EVIDENCE ─────────────────────────────┐
 │ observation  (immutable, partitioned daily, 14 d)                 │
 │ syslog_message / snmp_trap (partitioned daily, 30 d)              │
 └───────────────┬───────────────────────────────────────────────────┘
                 │ reconciler (SPEC-002) / sighting tracker / event normalizer
                 ▼
 ┌─────────────── CURRENT STATE (relational) ──────────────┐   ┌─────── HISTORY ───────┐
 │ device, interface, address_assignment, vlan, endpoint,  │──►│ change_record         │
 │ fdb_entry, arp_entry, neighbor, topology_link, …        │   │ (partitioned monthly, │
 │ sightings are interval rows: first_seen … ended_at      │   │  13 months)           │
 └─────────────────────────────────────────────────────────┘   └───────────────────────┘
 ┌──────────────────── TIME SERIES (MetricStore only) ─────────────────────┐
 │ metric_*_raw (daily partitions, 30 d)  →  metric_*_1h (monthly, 13 mo)  │
 └─────────────────────────────────────────────────────────────────────────┘
 ┌──────────── OPERATIONS & SECURITY ────────────┐
 │ job/job_run (queue), event, alert, audit_record (append-only, ≥ 1 y), vault │
 └────────────────────────────────────────────────┘
```

Rules:
- **Plugins and collectors never write to the database** (ADR-005). They emit observations; core modules materialize state.
- **IP is never identity** (QA-004). Devices are keyed by a uuid; IPs live in `address_assignment` / `ip_address`.
- **Inferred ≠ observed** (QA-006). Topology and endpoint attachment carry `method`, `confidence` and evidence references.
- **One owner module per table.** Each table in §4 names its owning Go module; other modules read through that module's repository interface, never with ad-hoc SQL on another module's tables. Metric tables are reachable only through `MetricStore`.

### 3.2 Global conventions

| Topic | Convention |
|---|---|
| Schema | All tables in schema `onm` (extensions in `public`). One schema keeps `search_path`, backup and grants simple; module ownership is documented per table instead. |
| Primary keys | `id uuid` **UUID v7**, generated by the application (`github.com/google/uuid` `NewV7`). PostgreSQL 16 has no native v7 generator; a SQL helper `onm.uuid_v7()` (pure plpgsql) exists only for seeds/tests. When PG 18+ becomes the minimum, it may switch to the native `uuidv7()`. v7 keeps b-tree inserts append-ordered and makes `id` roughly time-sortable. |
| Exceptions to uuid | High-volume metric rows have no surrogate key (natural PK `(entity_id, ts)`). Lookup/enum tables use `text` keys (`role.key`). `collector.num smallint` is a compact surrogate used in high-volume tables (§3.4). `metric_series.id bigint` (generic plugin metrics). |
| Time | `timestamptz` everywhere, stored and compared in UTC. Columns end in `_at` (instants) or are `first_seen`/`last_seen`/`ended_at` (sightings). Durations: `interval`. |
| Addressing | `inet` for host addresses (`/32` or `/128` implied), `inet` with mask for interface addresses (e.g. `10.0.1.5/24`), `cidr` for networks/scopes, `macaddr` for 48-bit MACs. EUI-64 identifiers (rare) go into `text` identifier values. |
| Enumerations | `text` + `CHECK (col IN (…))`, not PostgreSQL `ENUM` types (adding a value to a CHECK is a simple migration; dropping an ENUM value is not). Values are lower `snake_case`. |
| Flexible attributes | `jsonb` only for (a) vendor/plugin-specific extras (`attributes`), (b) evidence payloads, (c) rule parameters validated by a JSON schema in code. Anything filtered or joined on is a real column. |
| Names | Singular `snake_case` table names; FK columns `<table>_id`; booleans `is_…`/`has_…` only when not obvious; indexes `ix_<table>__<cols>`, unique `ux_…`, check `ck_…`, FK `fk_<table>__<col>`. |
| Text | `text` with `CHECK (char_length(x) <= N)` where a limit matters; `citext` for usernames/emails. |
| Row audit columns | Mutable tables: `created_at timestamptz NOT NULL DEFAULT now()`, `updated_at timestamptz NOT NULL DEFAULT now()` (maintained by the repository, not triggers, to keep behaviour explicit and testable). |
| FKs | Declared for all relational links. `ON DELETE RESTRICT` by default; `CASCADE` only for pure child rows (listed). No FKs *into* partitioned evidence/metric tables (they expire); references to them are "soft" (`*_observation_id`) and may dangle after retention. |
| Extensions | `citext`, `btree_gist` (exclusion constraints on intervals), `pg_trgm` (name search). All are in PostgreSQL contrib. |

### 3.3 Soft delete, lifecycle and absence

Three distinct mechanisms, never mixed:

| Mechanism | Used by | Meaning | Uniqueness |
|---|---|---|---|
| `deleted_at timestamptz NULL` | User-managed config: `site`, `location`, `discovery_scope`, `credential_profile`, `job`, `alert_rule`, `notification_channel`, `maintenance_window`, `app_user`, `device` (user removed it). | Hidden from normal queries; restorable; referenced history stays valid. | Unique indexes are **partial**: `WHERE deleted_at IS NULL`. |
| `lifecycle_state` / `absent_since` | Observed inventory: `device`, `interface`, `device_component`. | The thing exists in inventory but was not seen in the last discovery (`absent_since`) or the operator marked it `retired`. | Unchanged. |
| `ended_at timestamptz NULL` | Sighting intervals: `address_assignment`, `fdb_entry`, `arp_entry`, `neighbor`, `interface_vlan`, `topology_link`, `endpoint_attachment`. | The fact stopped being observed at `ended_at` (open interval = currently true). | Partial unique on the natural key `WHERE ended_at IS NULL`. |

Hard deletion happens only through retention jobs (§3.7) and an admin "purge" action that is audited. Deleting history outside configured retention is a G2 owner action (AGENT_WORKFLOW §3).

A merged device (ADR-013) is soft-deleted with `merged_into_id` set; nothing is physically moved, so a merge can be reversed (§4.7).

### 3.4 Site and collector attribution (ADR-012)

- Every **site-scoped** table has `site_id uuid NOT NULL REFERENCES site`. In v1 there is exactly one site (`site #1`) and one built-in collector.
- Every **observed** row (observation, sightings, syslog/trap, events from devices, job runs) carries `collector_id uuid NOT NULL` — the collector that produced it (for interval rows: the collector that last confirmed it).
- **High-volume metric rows** carry `collector_num smallint` instead of the 16-byte uuid; `collector.num` is unique and never reused. The site is derived through the entity (`device.site_id`) and, redundantly, through the collector (a collector belongs to exactly one site).
- Cross-site references are forbidden: a `CHECK` cannot enforce this across tables, so repositories verify `site_id` equality on insert and an integration test asserts it (AC-9).

### 3.5 Provenance and history

1. **Evidence — `observation`.** Immutable record of one normalized collector/plugin output (one device × one observation kind × one run). It carries `site_id`, `collector_id`, `job_run_id`, `source` (built-in protocol or plugin key + version), `target`, `kind`, `identifiers` and `payload`. Identical consecutive payloads (same `subject_key` + `kind` + `payload_hash`) are stored as a stub row with `payload = NULL` and `same_as_id` set: provenance is kept without re-storing the same 20 KB FDB table every 15 minutes.
2. **Current state** rows keep `last_observation_id` (soft reference) and `source` so the UI can answer "where did this value come from?" while the observation is retained (14 days default).
3. **History — `change_record`.** Every create/update/delete/merge/split/restore of an inventory, identity or topology entity writes one row with a field-level diff (`{"field": [old, new]}`), the cause (`observation`, `user`, `reconciler`, `system`, `retention`) and the cause id (observation id, user id, merge id). Kept 13 months (PRD §4). Volatile operational fields (`oper_status`, `last_seen`, counters) are **excluded** from change history — their changes become events or metrics instead.
4. **Sightings** (ARP, FDB, LLDP/CDP, address assignments, VLAN membership, attachment) are modelled as intervals `first_seen … last_seen [… ended_at]`. A poll that sees the same fact only bumps `last_seen` and `collector_id`; a disappearance closes the interval; a reappearance opens a new row. This gives "when was MAC X on port Y" queries without storing a row per poll.
5. **Audit** (`audit_record`) is separate from change history: it records *who did what* through the API/system (logins, credential access, merges, rule changes, purges), is append-only and kept ≥ 1 year (ADR-008).

### 3.6 Job model (ADR-004)

- `job` = a persisted **definition** (what, where, schedule). `job_run` = one **execution**, and is also the **durable queue row** (`SELECT … FOR UPDATE SKIP LOCKED` on `status = 'queued' AND run_after <= now()`), with a lease (`lease_owner`, `lease_expires_at`) so crashed workers' runs are re-queued.
- High-frequency polling (availability, counters, health) is **not** queued per poll: the in-memory scheduler reads `poll_profile`/`job` schedules from Postgres and writes results straight to `MetricStore` (ADR-004). It records one `job_run` per *poll cycle summary* only when a cycle fails or on a configurable sample (default: none), to avoid flooding the queue.
- Remote collectors (M5) receive runs over the gRPC stream; `job_run.collector_id` says who executes. The dequeue index is per collector.
- Assumption **A-6:** we do not adopt an external queue library's schema (e.g. River, MPL-2.0) in v1; `job_run` is our queue. If the owner prefers River, its tables are added by its own migrations and `job_run` keeps only the domain record (OQ-4).

### 3.7 Retention

| Data | Table(s) | Default | Mechanism |
|---|---|---|---|
| Raw metrics (availability, interface, health, generic) | `metric_*_raw` | 30 days | `DROP`/`DETACH` daily partitions |
| Hourly rollups | `metric_*_1h` | 13 months | drop monthly partitions |
| Observations | `observation` | 14 days (configurable 7–30) | drop daily partitions |
| Syslog, traps | `syslog_message`, `snmp_trap` | 30 days (configurable) | drop daily partitions |
| Events | `event` | 180 days | drop monthly partitions |
| Change history | `change_record` | 13 months | drop monthly partitions |
| Audit | `audit_record` | 13 months minimum (≥ 1 year), configurable upward only | drop monthly partitions (maintenance role only) |
| ARP/FDB/neighbour/endpoint sightings | interval tables | 90 days after `ended_at` | batched `DELETE … WHERE ended_at < now() - '90 days' LIMIT 5000` loop |
| Endpoints | `endpoint` | 90 days after `last_seen` (unless promoted or pinned) | batched delete |
| Job runs | `job_run` | 90 days after `finished_at` | batched delete |
| Alerts, notifications | `alert`, `notification` | 180 days after resolution / send | batched delete |
| Config snapshots | `config_snapshot`, `config_blob` | last 90 versions per device | delete older rows, then GC unreferenced blobs |
| Sessions, enrollment tokens | `user_session`, `collector_enrollment` | on expiry + 7 days | batched delete |

Retention settings live in `setting` (key `retention.*`); the retention worker is a `job` of kind `maintenance.retention`, runs hourly, and audits each partition drop.

### 3.8 Partition management

- Declarative range partitioning on the time column. **No default partition** (it would make detach/attach slow and hide clock bugs). An insert for a missing partition fails loudly; the writer logs and counts it (`onm_metric_rejected_total`).
- A **partition manager** (Go, `internal/platform/partman`) runs at start-up and hourly: creates daily partitions **3 days ahead** and monthly partitions **2 months ahead**, and drops expired ones per §3.7. It is idempotent and holds an advisory lock.
- Partition names: `<parent>_p<YYYYMMDD>` (daily) or `<parent>_p<YYYYMM>` (monthly).
- Late data from remote collectors that buffered offline (ADR-012): accepted as long as the partition still exists (i.e. within retention); older data is dropped and counted.
- Migrations create only the parent table and indexes; they never create dated partitions.

## 4. Contracts — schema

> Column tables use: **N** = nullable. Types are PostgreSQL types. "Owner" is the Go module that owns writes. Every mutable table also has `created_at`/`updated_at` (§3.2) unless stated; they are omitted from the column lists for brevity.

### 4.1 Platform

**`setting`** — Owner: `platform`. Key/value server settings (retention, defaults). PK `key`.

| Column | Type | N | Notes |
|---|---|---|---|
| key | text | | PK, e.g. `retention.metrics.raw_days` |
| value | jsonb | | validated against a schema in code |
| updated_by | uuid | ✓ | FK `app_user` |

**`schema_migration`** — Owner: migration runner (§4.18). Not domain data.

### 4.2 Sites, locations, collectors

**`site`** — Owner: `inventory`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| slug | text | | `ux_site__slug WHERE deleted_at IS NULL`; `^[a-z0-9-]{1,40}$` |
| name | text | | ≤ 120 |
| timezone | text | | IANA name, default `'UTC'`; used for schedules and reports |
| address | text | ✓ | |
| attributes | jsonb | | default `'{}'` |
| deleted_at | timestamptz | ✓ | soft delete |

**`location`** — Owner: `inventory`. Building/floor/rack tree inside a site.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | FK `site` |
| parent_id | uuid | ✓ | FK `location` (same site, checked in repo) |
| name | text | | `ux_location__site_parent_name (site_id, coalesce(parent_id, '00000000-…'), name) WHERE deleted_at IS NULL` |
| kind | text | | CHECK in (`building`,`floor`,`room`,`rack`,`other`) |
| deleted_at | timestamptz | ✓ | |

**`collector`** — Owner: `collector`. The built-in collector is row #1 (`kind='builtin'`, `num=1`).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| num | smallint | | `ux_collector__num`; identity, never reused; used in metric rows |
| site_id | uuid | | FK `site` |
| name | text | | `ux_collector__site_name` |
| kind | text | | CHECK in (`builtin`,`remote`) |
| status | text | | CHECK in (`pending`,`online`,`offline`,`disabled`,`revoked`) |
| version | text | ✓ | collector build version |
| cert_fingerprint | bytea | ✓ | SHA-256 of mTLS client cert (M5) |
| enrolled_at | timestamptz | ✓ | |
| last_seen_at | timestamptz | ✓ | heartbeat |
| buffered_backlog | integer | ✓ | last reported offline-buffer size |

**`collector_enrollment`** — Owner: `collector` (M5). One-time tokens (ADR-012).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | FK `site` |
| token_hash | bytea | | SHA-256 of the token; `ux_collector_enrollment__token_hash`. Token itself is never stored. |
| expires_at | timestamptz | | |
| used_at | timestamptz | ✓ | |
| collector_id | uuid | ✓ | FK `collector`, set when used |
| created_by | uuid | | FK `app_user` |

### 4.3 Identity, access and audit (ADR-008)

**`app_user`** — Owner: `auth`. (`user` is a reserved word.)

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| username | citext | | `ux_app_user__username WHERE deleted_at IS NULL` |
| display_name | text | | |
| email | citext | ✓ | `ux_app_user__email WHERE deleted_at IS NULL AND email IS NOT NULL` |
| password_hash | text | ✓ | Argon2id PHC string; NULL for OIDC-only users |
| mfa_vault_entry_id | uuid | ✓ | FK `vault_entry` (TOTP secret, M3) |
| status | text | | CHECK in (`active`,`locked`,`disabled`) |
| locale | text | | CHECK in (`en`,`vi`); default `en` |
| failed_logins | smallint | | default 0 |
| last_login_at | timestamptz | ✓ | |
| password_changed_at | timestamptz | ✓ | |
| deleted_at | timestamptz | ✓ | |

**`role`** — Owner: `auth`. Seeded, not user-editable in v1.

| Column | Type | N | Notes |
|---|---|---|---|
| key | text | | PK: `viewer`, `operator`, `admin` |
| description | text | | |
| permissions | text[] | | e.g. `{inventory.read, discovery.run, alert.ack}`; the permission catalogue lives in code, this column is informational + used by tests |

**`user_role`** — Owner: `auth`.

| Column | Type | N | Notes |
|---|---|---|---|
| user_id | uuid | | FK `app_user` ON DELETE CASCADE |
| role_key | text | | FK `role` |
| site_id | uuid | ✓ | NULL = all sites. Per-site scoping is modelled now, enforced from M5. |
| | | | PK `(user_id, role_key, site_id)` via `ux_user_role (user_id, role_key, coalesce(site_id, nil_uuid))` |

**`auth_identity`** — Owner: `auth` (M3–M4, OIDC). `id`, `user_id` FK, `provider` text, `subject` text, `ux (provider, subject)`, `last_login_at`.

**`user_session`** — Owner: `auth`. Server-side sessions behind HTTP-only cookies.

| Column | Type | N | Notes |
|---|---|---|---|
| id_hash | bytea | | PK; SHA-256 of the cookie value |
| user_id | uuid | | FK `app_user` ON DELETE CASCADE; `ix_user_session__user_id` |
| created_at | timestamptz | | |
| last_seen_at | timestamptz | | |
| expires_at | timestamptz | | `ix_user_session__expires_at` (cleanup) |
| client_ip | inet | ✓ | |
| user_agent | text | ✓ | ≤ 400 |
| mfa_passed | boolean | | default false |

**`api_token`** — Owner: `auth`. Scoped tokens for automation.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| user_id | uuid | | FK `app_user` (token acts as this user, narrowed by scopes) |
| name | text | | `ux_api_token__user_name WHERE revoked_at IS NULL` |
| prefix | text | | first 8 chars shown in UI, `ux_api_token__prefix` |
| token_hash | bytea | | SHA-256 of the full random token (≥ 256-bit entropy, so no slow hash needed — SPEC-004 to confirm) |
| scopes | text[] | | subset of the user's permissions |
| expires_at | timestamptz | ✓ | |
| last_used_at | timestamptz | ✓ | updated at most once per minute |
| revoked_at | timestamptz | ✓ | |

**`audit_record`** — Owner: `audit`. **Append-only**, partitioned monthly by `occurred_at`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK `(id, occurred_at)` |
| occurred_at | timestamptz | | partition key |
| actor_type | text | | CHECK in (`user`,`api_token`,`system`,`collector`,`plugin`) |
| actor_id | uuid | ✓ | |
| actor_name | text | ✓ | denormalized, survives user deletion |
| action | text | | dotted verb, e.g. `credential.read`, `device.merge`, `auth.login_failed` |
| target_type | text | ✓ | |
| target_id | uuid | ✓ | |
| site_id | uuid | ✓ | |
| outcome | text | | CHECK in (`success`,`denied`,`error`) |
| correlation_id | text | ✓ | request/job correlation id |
| client_ip | inet | ✓ | |
| details | jsonb | | never contains secrets (redacted by the writer) |
| prev_hash | bytea | ✓ | **Assumption A-7:** optional hash chain for tamper evidence, decided by SPEC-004 |

Indexes: `ix_audit_record__occurred_at` (BRIN), `ix_audit_record__target (target_type, target_id, occurred_at DESC)`, `ix_audit_record__actor (actor_id, occurred_at DESC)`, `ix_audit_record__action (action, occurred_at DESC)`.
Grants: `onm_app` has `INSERT, SELECT` only; `UPDATE/DELETE/TRUNCATE` are revoked. Partition drop runs as `onm_maint` (§4.18).

### 4.4 Credential vault and credential profiles (ADR-008)

**`vault_entry`** — Owner: `vault`. Envelope-encrypted secret. Secrets never leave the `vault` module in plaintext except to the collector/plugin call that needs them (ADR-005), and never through the API.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| purpose | text | | CHECK in (`device_credential`,`notification_secret`,`mfa_totp`,`config_unredacted_key`,`plugin_secret`) |
| provider | text | | CHECK in (`local`,`external`); `external` reserved for a future KMS/secret store (old `CredentialReference`) |
| algorithm | text | | e.g. `aes-256-gcm` (SPEC-004 decides) |
| kek_id | text | | identifier/version of the key-encryption key derived from the master key; enables rotation |
| wrapped_dek | bytea | ✓ | data-encryption key encrypted with the KEK |
| nonce | bytea | ✓ | |
| ciphertext | bytea | ✓ | encrypted secret material (a JSON object, e.g. `{"auth_pass":…, "priv_pass":…}`) |
| external_ref | text | ✓ | for `provider='external'` |
| version | integer | | increments on rotation |
| rotated_at | timestamptz | ✓ | |
| CHECK | | | `(provider='local' AND ciphertext IS NOT NULL AND wrapped_dek IS NOT NULL AND nonce IS NOT NULL) OR (provider='external' AND external_ref IS NOT NULL)` |

AAD for encryption = `id || purpose || version`, so a ciphertext cannot be moved between rows. `ix_vault_entry__kek_id` serves re-wrap on KEK rotation. Every decrypt writes an `audit_record` (`credential.use` for job use is aggregated per job run; `credential.read` for admin actions).

**`credential_profile`** — Owner: `discovery`. Non-secret part of a credential.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | ✓ | NULL = usable in all sites |
| name | text | | `ux_credential_profile__name (coalesce(site_id,nil), name) WHERE deleted_at IS NULL` |
| kind | text | | CHECK in (`snmp_v2c`,`snmp_v3`,`ssh_password`,`ssh_key`,`http_basic`,`api_token`) |
| params | jsonb | | non-secret: SNMPv3 username, auth/priv protocol, context, port, SSH username, timeouts. Schema per `kind` in code. |
| vault_entry_id | uuid | | FK `vault_entry` (community, passphrases, keys, tokens) |
| deleted_at | timestamptz | ✓ | |

**`discovery_scope_credential`** — Owner: `discovery`. Which profiles to try, in order, for a scope.
`(discovery_scope_id FK CASCADE, credential_profile_id FK, priority smallint)`; PK `(discovery_scope_id, credential_profile_id)`; `ux (discovery_scope_id, priority)`.

**`device_credential`** — Owner: `discovery`. The profile that last worked per device and protocol, so polls do not re-try every profile.

| Column | Type | N | Notes |
|---|---|---|---|
| device_id | uuid | | FK `device` ON DELETE CASCADE |
| protocol | text | | CHECK in (`snmp`,`ssh`,`api`) |
| credential_profile_id | uuid | | FK `credential_profile` |
| last_success_at | timestamptz | ✓ | |
| last_failure_at | timestamptz | ✓ | |
| failure_count | integer | | default 0 |
| | | | PK `(device_id, protocol)` |

### 4.5 Discovery scopes and jobs

**`discovery_scope`** — Owner: `discovery`. The authorized allow-list (threat model F9): discovery never touches an address outside an enabled scope's include ranges.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | FK `site` |
| collector_id | uuid | ✓ | FK `collector`; NULL = site's default collector |
| name | text | | `ux_discovery_scope__site_name WHERE deleted_at IS NULL` |
| methods | text[] | | subset of `{icmp, tcp, arp, snmp, plugin}`; CHECK `methods <@ ARRAY[...]` |
| max_rate_pps | integer | | CHECK `1..10000`; default 50 |
| max_concurrency | smallint | | CHECK `1..256`; default 16 |
| enabled | boolean | | |
| authorized_by | uuid | ✓ | FK `app_user`; required before `enabled` (CHECK `NOT enabled OR authorized_by IS NOT NULL`) |
| authorized_at | timestamptz | ✓ | |
| deleted_at | timestamptz | ✓ | |

**`discovery_scope_range`** — Owner: `discovery`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| discovery_scope_id | uuid | | FK ON DELETE CASCADE |
| network | cidr | | CHECK `masklen(network) >= 16` for IPv4 and `>= 64` for IPv6 (prevents accidental /8 sweeps; SPEC-004 may tighten) |
| mode | text | | CHECK in (`include`,`exclude`) |

Index: `ix_discovery_scope_range__network USING gist (network inet_ops)` — serves "is this address inside an authorized scope?" (`network >>= $addr`).

**`job`** — Owner: `scheduler`. Persisted job definition.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | FK `site` |
| kind | text | | CHECK in (`discovery.scope`,`discovery.device`,`poll.availability`,`poll.interfaces`,`poll.health`,`sightings.l2l3`,`config.backup`,`notify.deliver`,`maintenance.retention`,`maintenance.rollup`,`maintenance.partitions`,`report.generate`) |
| name | text | | |
| target_type | text | ✓ | `discovery_scope`, `device`, `tag`, … |
| target_id | uuid | ✓ | |
| target_selector | jsonb | ✓ | e.g. `{"tags":["core"]}` |
| schedule | text | ✓ | cron expression (5-field) evaluated in `site.timezone`; NULL = on demand only |
| interval | interval | ✓ | alternative to cron for polls (e.g. `60 s`) |
| params | jsonb | | kind-specific |
| enabled | boolean | | |
| timeout | interval | | default `30 min` |
| max_attempts | smallint | | default 3 |
| created_by | uuid | ✓ | FK `app_user` |
| deleted_at | timestamptz | ✓ | |
| CHECK | | | `schedule IS NULL OR interval IS NULL` |

Index: `ix_job__enabled_kind (kind) WHERE enabled AND deleted_at IS NULL`.

**`job_run`** — Owner: `scheduler`. Execution record **and** queue row.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| job_id | uuid | ✓ | FK `job`; NULL for ad-hoc runs |
| site_id | uuid | | FK `site` |
| collector_id | uuid | | FK `collector` that executes it |
| kind | text | | copied from job (same CHECK) |
| status | text | | CHECK in (`queued`,`running`,`succeeded`,`failed`,`cancelled`,`timed_out`) |
| priority | smallint | | default 100; lower runs first |
| run_after | timestamptz | | |
| attempt | smallint | | default 0 |
| max_attempts | smallint | | |
| lease_owner | text | ✓ | worker/collector instance id |
| lease_expires_at | timestamptz | ✓ | |
| started_at / finished_at | timestamptz | ✓ | |
| params | jsonb | | effective params |
| progress | jsonb | ✓ | `{done, total, phase}` for SSE |
| stats | jsonb | ✓ | e.g. `{hosts_probed, devices_found, observations}` |
| error | text | ✓ | last error, ≤ 4000 chars, no secrets |
| requested_by | uuid | ✓ | FK `app_user` |
| correlation_id | text | | |
| dedupe_key | text | ✓ | `ux_job_run__dedupe_key WHERE status IN ('queued','running')` prevents duplicate concurrent runs of the same job/target |

Indexes: `ix_job_run__dequeue (collector_id, priority, run_after) WHERE status = 'queued'`; `ix_job_run__lease (lease_expires_at) WHERE status = 'running'`; `ix_job_run__job (job_id, created_at DESC)`; `ix_job_run__finished (finished_at) WHERE finished_at IS NOT NULL` (retention).

### 4.6 Inventory

**`device`** — Owner: `inventory` (state written by the reconciler, SPEC-002).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK — the stable device identity; **never** derived from an IP |
| site_id | uuid | | FK `site` |
| location_id | uuid | ✓ | FK `location` |
| display_name | text | | user-editable; defaults to `sys_name` or the mgmt IP text |
| sys_name | text | ✓ | SNMP sysName / hostname as reported |
| vendor | text | ✓ | normalized vendor key, e.g. `cisco`, `mikrotik` |
| model | text | ✓ | |
| platform | text | ✓ | OS family, e.g. `ios-xe`, `routeros` |
| os_version | text | ✓ | |
| serial | text | ✓ | primary chassis serial (all serials in `device_identifier`/`device_component`) |
| sys_object_id | text | ✓ | dotted OID |
| base_mac | macaddr | ✓ | |
| mgmt_ip | inet | ✓ | preferred management address (a *hint*, not identity) |
| role | text | | CHECK in (`router`,`switch`,`firewall`,`access_point`,`wireless_controller`,`server`,`ups`,`printer`,`other`,`unknown`) |
| lifecycle_state | text | | CHECK in (`discovered`,`managed`,`unmanaged`,`retired`) |
| availability | text | | CHECK in (`up`,`down`,`unreachable`,`unknown`) — latest, from the poller |
| is_pinned | boolean | | operator-confirmed; reconciler never auto-merges a pinned device away |
| tags | text[] | | default `'{}'` |
| attributes | jsonb | | vendor extras |
| first_seen | timestamptz | | |
| last_seen | timestamptz | ✓ | |
| absent_since | timestamptz | ✓ | set when a discovery of its scope did not see it |
| last_observation_id | uuid | ✓ | soft ref |
| merged_into_id | uuid | ✓ | FK `device`; set together with `deleted_at` on merge |
| deleted_at | timestamptz | ✓ | |

Indexes: `ix_device__site (site_id) WHERE deleted_at IS NULL`; `ix_device__mgmt_ip (mgmt_ip)`; `ix_device__serial (serial) WHERE serial IS NOT NULL`; `ix_device__base_mac (base_mac)`; `ix_device__tags USING gin (tags)`; `ix_device__name_trgm USING gin (display_name gin_trgm_ops)` (search box); `ix_device__last_seen (site_id, last_seen DESC)`.

**`device_component`** — Owner: `inventory`. ENTITY-MIB style physical components (chassis, stack member, module, PSU, fan, transceiver).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| device_id | uuid | | FK ON DELETE CASCADE |
| parent_id | uuid | ✓ | FK `device_component` |
| class | text | | CHECK in (`chassis`,`stack_member`,`module`,`power_supply`,`fan`,`transceiver`,`other`) |
| position | text | | slot/position key, `ux_device_component__device_class_position (device_id, class, position)` |
| name / descr / model / serial / hw_rev / fw_rev / sw_rev | text | ✓ | |
| absent_since | timestamptz | ✓ | |

Index: `ix_device_component__serial (serial) WHERE serial IS NOT NULL` (serial search, identity).

**`interface`** — Owner: `inventory`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| device_id | uuid | | FK `device` ON DELETE CASCADE |
| site_id | uuid | | denormalized from device (fast site filters, metric attribution) |
| name | text | | ifName (stable key). `ux_interface__device_name (device_id, name) WHERE deleted_at IS NULL` |
| if_index | integer | ✓ | **volatile** across reboots; not a key. `ix_interface__device_ifindex (device_id, if_index)` |
| descr | text | ✓ | ifDescr |
| alias | text | ✓ | ifAlias (user description on device) |
| if_type | integer | ✓ | IANAifType |
| kind | text | | CHECK in (`physical`,`lag`,`vlan`,`loopback`,`tunnel`,`virtual`,`wireless`,`other`) |
| parent_interface_id | uuid | ✓ | FK `interface` (LAG member → LAG, subinterface → parent) |
| mac | macaddr | ✓ | `ix_interface__mac` |
| speed_bps | bigint | ✓ | |
| mtu | integer | ✓ | |
| admin_status | text | ✓ | CHECK in (`up`,`down`,`testing`) |
| oper_status | text | ✓ | CHECK in (`up`,`down`,`testing`,`unknown`,`dormant`,`not_present`,`lower_layer_down`) — latest value, excluded from change history |
| duplex | text | ✓ | |
| poe_enabled | boolean | ✓ | |
| is_monitored | boolean | | polled for metrics; default `kind IN ('physical','lag','vlan') AND admin_status='up'` (set by code) |
| attributes | jsonb | | |
| first_seen / last_seen | timestamptz | | |
| absent_since | timestamptz | ✓ | |
| last_observation_id | uuid | ✓ | soft ref |
| deleted_at | timestamptz | ✓ | |

**`ip_address`** — Owner: `inventory`. Normalized address value (QA-004).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | FK |
| vrf | text | | default `''` (global table) |
| address | inet | | host address, CHECK `masklen(address) = CASE family(address) WHEN 4 THEN 32 ELSE 128 END` |
| dns_name | text | ✓ | reverse lookup result |
| first_seen / last_seen | timestamptz | | |

Indexes: `ux_ip_address__site_vrf_address (site_id, vrf, address)`; `ix_ip_address__address USING gist (address inet_ops)` (subnet containment queries).

**`address_assignment`** — Owner: `inventory`. IP on an interface over time.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | |
| ip_address_id | uuid | | FK `ip_address` |
| interface_id | uuid | | FK `interface` ON DELETE CASCADE |
| prefix | inet | | address with mask as configured, e.g. `10.0.1.1/24` |
| kind | text | | CHECK in (`primary`,`secondary`,`virtual`,`dhcp`,`link_local`) — `virtual` = VRRP/HSRP/CARP |
| collector_id | uuid | | last confirming collector |
| first_seen / last_seen | timestamptz | | |
| ended_at | timestamptz | ✓ | |
| last_observation_id | uuid | ✓ | |

Indexes: `ux_address_assignment__open (interface_id, ip_address_id) WHERE ended_at IS NULL`; `ix_address_assignment__ip (ip_address_id, first_seen DESC)` ("who had this IP when"); exclusion constraint is **not** used (virtual IPs legitimately overlap across devices).

**`ip_prefix`** — Owner: `topology`. L3 subnets derived from assignments, used for L3 topology.
`id uuid PK`, `site_id`, `vrf text`, `network cidr`, `vlan_id uuid NULL FK vlan`, `first_seen`, `last_seen`, `ended_at NULL`; `ux_ip_prefix__open (site_id, vrf, network) WHERE ended_at IS NULL`; `ix_ip_prefix__network USING gist (network inet_ops)`.

**`vlan`** — Owner: `inventory`. VLAN identity per site (per L2 domain).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | |
| l2_domain | text | | default `''`. **Assumption A-8:** one L2 domain per site in v1; the column lets SPEC-002/topology split VLAN 10 of two isolated switch islands later. |
| vid | smallint | | CHECK `vid BETWEEN 1 AND 4094` |
| name | text | ✓ | most common name reported (names may differ per device; per-device names in `interface_vlan.vlan_name`) |
| first_seen / last_seen | timestamptz | | |

`ux_vlan__site_domain_vid (site_id, l2_domain, vid)`.

**`device_vlan`** — VLANs defined on a device: `(device_id FK CASCADE, vlan_id FK, name text NULL, first_seen, last_seen, ended_at NULL)`; `ux … (device_id, vlan_id) WHERE ended_at IS NULL`.

**`interface_vlan`** — Owner: `inventory`. Port VLAN membership.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| interface_id | uuid | | FK CASCADE |
| vlan_id | uuid | | FK `vlan` |
| mode | text | | CHECK in (`access`,`trunk_tagged`,`trunk_native`,`voice`) |
| first_seen / last_seen | timestamptz | | |
| ended_at | timestamptz | ✓ | |

`ux_interface_vlan__open (interface_id, vlan_id, mode) WHERE ended_at IS NULL`; `ix_interface_vlan__vlan (vlan_id) WHERE ended_at IS NULL` ("ports in VLAN 20").

### 4.7 Identity reconciliation storage (ADR-013; depends on SPEC-002)

> **Assumptions A-1…A-3** (SPEC-002): identifier kinds, their strength classes and the merge-candidate states below are this spec's proposal. SPEC-002 owns the weights, thresholds and algorithm. If SPEC-002 adds identifier kinds, only the `kind` CHECK changes.

**`device_identifier`** — Owner: `identity`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | |
| device_id | uuid | | FK `device` |
| kind | text | | CHECK in (`chassis_serial`,`component_serial`,`lldp_chassis_mac`,`lldp_chassis_other`,`base_mac`,`interface_mac`,`sysobjectid_sysname`,`plugin_native_id`,`mgmt_ip`) |
| value | text | | normalized (lower-case hex MAC `aa:bb:…`, trimmed upper-case serial, `oid|sysname`) |
| strength | text | | CHECK in (`strong`,`medium`,`weak`) — `mgmt_ip` is always `weak` (never sufficient alone) |
| first_seen / last_seen | timestamptz | | |
| ended_at | timestamptz | ✓ | |
| source_observation_id | uuid | ✓ | soft ref |

Indexes: `ix_device_identifier__lookup (site_id, kind, value) WHERE ended_at IS NULL` — the reconciler's hot path; `ix_device_identifier__device (device_id)`; `ux_device_identifier__open (device_id, kind, value) WHERE ended_at IS NULL`.
Not unique across devices on purpose: two devices holding the same strong identifier is exactly the conflict that creates a `merge_candidate` (ADR-013 §3).

**`merge_candidate`** — Owner: `identity`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | |
| device_a_id | uuid | | FK `device` |
| device_b_id | uuid | ✓ | FK `device`; NULL when the candidate is "observation ↔ device" (no device created yet) |
| observation_id | uuid | ✓ | soft ref (the triggering observation) |
| score | numeric(5,2) | | reconciler score (SPEC-002) |
| reason | text | | CHECK in (`strong_conflict`,`below_threshold`,`identifier_moved`,`split_suspected`) |
| evidence | jsonb | | matching/conflicting identifiers with values and sources |
| status | text | | CHECK in (`open`,`accepted`,`rejected`,`superseded`,`expired`) |
| decided_by | uuid | ✓ | FK `app_user` |
| decided_at | timestamptz | ✓ | |
| device_merge_id | uuid | ✓ | FK `device_merge` when accepted |

Indexes: `ux_merge_candidate__open_pair (site_id, least(device_a_id, device_b_id), greatest(device_a_id, device_b_id)) WHERE status = 'open' AND device_b_id IS NOT NULL`; `ix_merge_candidate__status (site_id, status, created_at DESC)`.

**`device_merge`** — Owner: `identity`. Reversible merge/split ledger (ADR-013 §5).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | |
| op | text | | CHECK in (`merge`,`split`) |
| survivor_device_id | uuid | | FK `device` |
| merged_device_id | uuid | | FK `device` (soft-deleted, `merged_into_id = survivor`) for merges; the new device for splits |
| moved | jsonb | | ids of identifiers, interfaces, components, sightings re-pointed — enough to reverse |
| performed_by | uuid | ✓ | FK `app_user`; NULL = reconciler auto-merge |
| performed_at | timestamptz | | |
| reverted_at | timestamptz | ✓ | |
| reverted_by | uuid | ✓ | |

### 4.8 Evidence: observations

**`observation`** — Owner: `ingest`. Immutable; partitioned **daily** by `observed_at`; retention 14 days.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK `(id, observed_at)` |
| observed_at | timestamptz | | partition key (collector clock, validated within ±5 min of server receive time; else `received_at` is used and flagged) |
| received_at | timestamptz | | |
| site_id | uuid | | ADR-012 |
| collector_id | uuid | | ADR-012 |
| job_run_id | uuid | ✓ | soft ref |
| source | text | | `builtin:snmp`, `builtin:icmp`, `builtin:lldp`, `plugin:<plugin_key>` |
| source_version | text | ✓ | plugin semver / collector version |
| target | inet | ✓ | address the collector talked to |
| kind | text | | observation kind, e.g. `device.system`, `device.entity`, `interface.table`, `ip.addresses`, `vlan.table`, `fdb.table`, `arp.table`, `neighbor.lldp`, `neighbor.cdp`, `config.snapshot`, `availability.probe` — **Assumption A-4:** final list from SPEC-003 |
| schema_version | smallint | | version of the canonical payload schema for `kind` |
| subject_key | text | | stable key of what was observed, used for dedupe (e.g. `target` + best identifier) |
| identifiers | jsonb | | identifier candidates (kind/value pairs) for the reconciler |
| payload | jsonb | ✓ | canonical normalized payload; NULL for a dedupe stub |
| payload_hash | bytea | | SHA-256 of canonical JSON |
| same_as_id | uuid | ✓ | previous observation with the same `payload_hash` (stub rows) |
| device_id | uuid | ✓ | set after reconciliation (soft ref; not updated on later merges) |
| status | text | | CHECK in (`accepted`,`rejected_schema`,`rejected_scope`,`quarantined`) — invalid plugin output is kept for diagnosis but never materialized |

Indexes (on the parent, inherited per partition): `ix_observation__subject (subject_key, kind, observed_at DESC)` (dedupe lookup, "latest evidence for X"); `ix_observation__device (device_id, observed_at DESC) WHERE device_id IS NOT NULL`; `ix_observation__job_run (job_run_id) WHERE job_run_id IS NOT NULL`.
Updates allowed only on `device_id` and `status` (by the reconciler, once); everything else is immutable.

### 4.9 L2/L3 sightings

All are interval rows (§3.5 item 4), carry `site_id` + `collector_id` and `last_observation_id`, and are written by the sighting tracker in module `l2l3`.

**`fdb_entry`** — MAC learned on a switch port.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id / collector_id | uuid | | |
| device_id | uuid | | FK `device` (the switch) |
| interface_id | uuid | ✓ | FK `interface`; NULL when the bridge port cannot be mapped |
| vlan_vid | smallint | ✓ | as reported (not FK: VLAN rows may not exist for every FDB VLAN) |
| mac | macaddr | | |
| entry_type | text | | CHECK in (`learned`,`static`,`self`,`other`) |
| first_seen / last_seen | timestamptz | | |
| ended_at | timestamptz | ✓ | |
| last_observation_id | uuid | ✓ | |

Indexes: `ux_fdb_entry__open (device_id, coalesce(vlan_vid,0), mac) WHERE ended_at IS NULL`; `ix_fdb_entry__mac (site_id, mac, last_seen DESC)` ("where is MAC X"); `ix_fdb_entry__interface (interface_id) WHERE ended_at IS NULL` ("what is behind port Y"); `ix_fdb_entry__ended (ended_at) WHERE ended_at IS NOT NULL` (retention).

**`arp_entry`** — IP↔MAC binding seen in a router/L3 switch/firewall table.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id / collector_id | uuid | | |
| device_id | uuid | | FK `device` (the L3 device) |
| interface_id | uuid | ✓ | FK `interface` |
| vrf | text | | default `''` |
| ip | inet | | host address |
| mac | macaddr | | |
| entry_type | text | | CHECK in (`dynamic`,`static`,`local`,`other`) |
| first_seen / last_seen / ended_at | timestamptz | | `ended_at` nullable |
| last_observation_id | uuid | ✓ | |

Indexes: `ux_arp_entry__open (device_id, vrf, ip, mac) WHERE ended_at IS NULL`; `ix_arp_entry__ip (site_id, ip, last_seen DESC)`; `ix_arp_entry__mac (site_id, mac, last_seen DESC)`; `ix_arp_entry__ended (ended_at) WHERE ended_at IS NOT NULL`.

**`neighbor`** — LLDP/CDP adjacency as reported by the local device (raw, before topology inference).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id / collector_id | uuid | | |
| device_id | uuid | | FK local device |
| local_interface_id | uuid | ✓ | FK `interface` |
| protocol | text | | CHECK in (`lldp`,`cdp`,`other`) — `other` for plugin-native discovery (e.g. MNDP) |
| remote_chassis_id | text | | as reported |
| remote_chassis_id_subtype | text | ✓ | LLDP subtype (`mac`,`network_address`,`local`,…) |
| remote_port_id | text | ✓ | |
| remote_port_id_subtype | text | ✓ | |
| remote_port_descr | text | ✓ | |
| remote_sys_name | text | ✓ | |
| remote_sys_descr | text | ✓ | |
| remote_mgmt_ip | inet | ✓ | |
| remote_capabilities | text[] | ✓ | e.g. `{bridge,router}` |
| remote_platform | text | ✓ | CDP platform |
| remote_device_id | uuid | ✓ | FK `device` — resolved by the reconciler; NULL if unknown/unmanaged |
| remote_interface_id | uuid | ✓ | FK `interface` — resolved |
| first_seen / last_seen / ended_at | timestamptz | | |
| last_observation_id | uuid | ✓ | |

Indexes: `ux_neighbor__open (device_id, coalesce(local_interface_id, nil), protocol, remote_chassis_id, coalesce(remote_port_id,'')) WHERE ended_at IS NULL`; `ix_neighbor__remote_chassis (site_id, remote_chassis_id)` (identity lookups); `ix_neighbor__remote_device (remote_device_id) WHERE ended_at IS NULL`.

### 4.10 Endpoints

**`endpoint`** — Owner: `endpoints`. A host seen only through ARP/FDB/DHCP (ADR-013 §4), keyed by MAC per site.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | |
| mac | macaddr | | `ux_endpoint__site_mac (site_id, mac)` |
| oui_vendor | text | ✓ | from bundled IEEE OUI table (`oui_vendor` below) |
| is_locally_administered | boolean | | randomized/private MAC flag (bit 1 of first octet) — UI warns that identity is weak |
| hostname | text | ✓ | DHCP/DNS/NetBIOS if known |
| last_ip | inet | ✓ | most recent ARP IP |
| display_name | text | ✓ | user label |
| tags | text[] | | |
| promoted_device_id | uuid | ✓ | FK `device` once the host becomes managed (ADR-013 §4) |
| is_pinned | boolean | | excluded from retention |
| first_seen / last_seen | timestamptz | | |
| attributes | jsonb | | |

Indexes: `ix_endpoint__last_ip (site_id, last_ip)`; `ix_endpoint__last_seen (site_id, last_seen DESC)`; `ix_endpoint__hostname_trgm USING gin (hostname gin_trgm_ops)`; `ix_endpoint__oui (oui_vendor)`.

**`endpoint_attachment`** — Owner: `endpoints`. "Where is it plugged in", over time (inferred from FDB: the edge port where the MAC is learned and which is not an uplink).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| endpoint_id | uuid | | FK CASCADE |
| interface_id | uuid | | FK `interface` (access port) |
| vlan_vid | smallint | ✓ | |
| method | text | | CHECK in (`fdb_edge`,`lldp`,`plugin`,`manual`) |
| confidence | smallint | | CHECK `0..100` (QA-006) |
| evidence | jsonb | | fdb_entry ids, uplink exclusions used |
| first_seen / last_seen / ended_at | timestamptz | | |

`ux_endpoint_attachment__open (endpoint_id) WHERE ended_at IS NULL` (one current location); `ix_endpoint_attachment__interface (interface_id) WHERE ended_at IS NULL`.

**`oui_vendor`** — reference data, loaded by migration/seed from the IEEE registry: `prefix text PK` (normalized hex, `aa:bb:cc` for MA-L; longer prefixes for MA-M/MA-S; longest-prefix match in code), `vendor text`, `registry text`.

### 4.11 Topology

**`topology_link`** — Owner: `topology`. Undirected link between two interfaces (or interface ↔ unknown endpoint), with evidence and confidence (QA-006).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | |
| layer | text | | CHECK in (`l2`,`l3`) |
| a_device_id / a_interface_id | uuid | | FKs; `a_interface_id` nullable |
| b_device_id / b_interface_id | uuid | ✓ | NULL `b_*` = link to an unmanaged/unknown neighbour (then `b_label` set) |
| b_label | text | ✓ | e.g. remote sysName when unresolved |
| method | text | | CHECK in (`lldp`,`cdp`,`lldp_cdp`,`fdb_inferred`,`l3_subnet`,`plugin`,`manual`) |
| confidence | smallint | | CHECK `0..100`; observed (LLDP both sides) ≈ 95+, one-sided ≈ 80, FDB inference lower — exact scoring in the topology spec |
| is_observed | boolean | | true only for direct protocol evidence; UI renders inferred links differently |
| evidence | jsonb | | `[{"type":"neighbor","id":…},{"type":"fdb_entry","id":…}]` |
| ip_prefix_id | uuid | ✓ | FK for `l3` links |
| first_seen / last_seen / ended_at | timestamptz | | |
| CHECK | | | `a_interface_id < b_interface_id OR b_interface_id IS NULL` — canonical ordering so each link exists once |

Indexes: `ux_topology_link__open (layer, a_interface_id, coalesce(b_interface_id, nil), method) WHERE ended_at IS NULL`; `ix_topology_link__a_device (a_device_id) WHERE ended_at IS NULL`; `ix_topology_link__b_device (b_device_id) WHERE ended_at IS NULL`; `ix_topology_link__site (site_id, layer) WHERE ended_at IS NULL` (map load).

### 4.12 Plugins and capabilities (depends on SPEC-003)

> **Assumption A-5** (SPEC-003): the manifest carries `plugin_key` (reverse-DNS id), semver, protocol range, a list of capabilities with model/firmware match rules, permissions and a config JSON schema. Tables store the manifest verbatim plus the indexed subset below.

**`plugin`** — Owner: `pluginhost`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| plugin_key | text | | e.g. `io.opennetmanager.mikrotik`; `ux_plugin__key_version (plugin_key, version)` |
| version | text | | semver |
| display_name | text | | |
| protocol_min / protocol_max | text | | `onm.plugin.v1` range |
| manifest | jsonb | | full manifest as installed |
| manifest_hash | bytea | | |
| signature_status | text | | CHECK in (`unsigned`,`valid`,`invalid`,`not_checked`) |
| enabled | boolean | | at most one enabled version per key: `ux_plugin__enabled_key (plugin_key) WHERE enabled` |
| config | jsonb | | validated against the manifest schema; secrets go to `vault_entry` via `plugin_secret` |
| health | text | | CHECK in (`unknown`,`healthy`,`degraded`,`crashed`,`disabled`) |
| health_detail | text | ✓ | |
| installed_by | uuid | ✓ | FK `app_user` |
| installed_at | timestamptz | | |

**`capability`** — Owner: `pluginhost`. Catalogue (seeded): `key text PK` (e.g. `inventory.read`, `interfaces.read`, `l2.fdb.read`, `l3.arp.read`, `neighbors.read`, `metrics.read`, `config.read`, `config.write`), `description`, `is_write boolean`. **`is_write = true` capabilities are rejected by the host until M6** (ADR-005); a CHECK on `plugin_capability` cannot see that flag, so the host enforces it and AC-12 tests it.

**`plugin_capability`** — `(plugin_id FK CASCADE, capability_key FK capability, match jsonb /* vendor/model/firmware rules */, priority smallint)`; PK `(plugin_id, capability_key)`; `ix_plugin_capability__capability (capability_key)`.

**`device_capability`** — Owner: `pluginhost`. Which provider serves which capability for a device (resolved by matching + verification).

| Column | Type | N | Notes |
|---|---|---|---|
| device_id | uuid | | FK CASCADE |
| capability_key | text | | FK `capability` |
| provider | text | | `builtin:snmp` or `plugin:<plugin_key>` |
| plugin_id | uuid | ✓ | FK `plugin` |
| status | text | | CHECK in (`supported`,`verified`,`failed`,`disabled`) |
| last_verified_at | timestamptz | ✓ | |
| detail | text | ✓ | |
| | | | PK `(device_id, capability_key, provider)` |

### 4.13 Config backup (ADR-011, M4)

**`config_blob`** — Owner: `configbackup`. Content-addressed, deduplicated.

| Column | Type | N | Notes |
|---|---|---|---|
| sha256 | bytea | | PK — hash of the **redacted** normalized text |
| size_bytes | integer | | uncompressed |
| compression | text | | CHECK in (`none`,`zstd`) |
| content | bytea | | redacted text, compressed (TOAST compression disabled for this column: `SET STORAGE EXTERNAL`) |
| unredacted_vault_entry_id | uuid | ✓ | FK `vault_entry` (`config_unredacted_key`): present only if admin opted in; the unredacted text is encrypted with that entry's DEK and stored in `unredacted_ciphertext` |
| unredacted_ciphertext | bytea | ✓ | |
| ref_count | integer | | maintained by the repository; GC deletes rows with 0 |

**`config_snapshot`** — Owner: `configbackup`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id / collector_id | uuid | | |
| device_id | uuid | | FK `device` |
| config_kind | text | | CHECK in (`running`,`startup`,`export`,`other`) |
| version_no | integer | | per (device, kind), increasing; `ux_config_snapshot__version (device_id, config_kind, version_no)` |
| captured_at | timestamptz | | |
| blob_sha256 | bytea | | FK `config_blob` |
| previous_snapshot_id | uuid | ✓ | FK self |
| is_change | boolean | | differs from previous (an identical pull only updates `last_confirmed_at` on the latest row) |
| last_confirmed_at | timestamptz | | |
| source | text | | `plugin:<key>` |
| plugin_version | text | ✓ | |
| job_run_id | uuid | ✓ | |
| redaction_rules_version | text | | |
| diff_stats | jsonb | ✓ | `{added, removed}` lines vs previous |

Indexes: `ix_config_snapshot__device (device_id, config_kind, captured_at DESC)`; `ix_config_snapshot__blob (blob_sha256)`.
Retention keeps the last 90 versions per `(device_id, config_kind)`; "version" = a row with `is_change = true`, so daily identical pulls do not consume versions.

### 4.14 Events, syslog and traps (M3)

**`syslog_message`** — Owner: `events`. Partitioned **daily** by `received_at`; retention 30 days.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK `(id, received_at)` |
| received_at | timestamptz | | |
| device_time | timestamptz | ✓ | timestamp from the message, if parseable |
| site_id / collector_id | uuid | | |
| source_ip | inet | | |
| device_id | uuid | ✓ | resolved by source IP / hostname (soft ref) |
| facility | smallint | | 0–23 |
| severity | smallint | | 0–7 |
| hostname / app_name / proc_id / msg_id | text | ✓ | |
| message | text | | ≤ 8 KB, truncated beyond |
| structured | jsonb | ✓ | RFC 5424 SD or parser output |

Indexes: `ix_syslog_message__received (received_at) BRIN`; `ix_syslog_message__device (device_id, received_at DESC)`; `ix_syslog_message__severity (severity, received_at DESC) WHERE severity <= 4`. Full-text search on `message` is out of scope for v1 (OQ-6).

**`snmp_trap`** — same partitioning/retention: `id`, `received_at`, `site_id`, `collector_id`, `source_ip inet`, `device_id NULL`, `version text`, `trap_oid text`, `varbinds jsonb`, `community_or_user text NULL` (never the secret; v2c community is *not* stored), `ix (trap_oid, received_at DESC)`, `ix (device_id, received_at DESC)`.

**`event`** — Owner: `events`. Normalized event (from syslog/trap rules, state changes, poll results, system). Partitioned **monthly** by `occurred_at`; retention 180 days.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK `(id, occurred_at)` |
| occurred_at | timestamptz | | |
| site_id | uuid | | |
| collector_id | uuid | ✓ | NULL for server-generated events |
| source_type | text | | CHECK in (`syslog`,`trap`,`poll`,`discovery`,`config`,`identity`,`system`,`plugin`) |
| source_ref | uuid | ✓ | syslog/trap/observation id (soft) |
| type | text | | dotted, e.g. `interface.down`, `device.unreachable`, `config.changed`, `identity.merge_candidate` |
| severity | text | | CHECK in (`info`,`warning`,`minor`,`major`,`critical`) |
| entity_type | text | ✓ | `device`, `interface`, `endpoint`, `collector`, … |
| entity_id | uuid | ✓ | |
| device_id | uuid | ✓ | denormalized for filters |
| summary | text | | ≤ 500, i18n key + params in `details` |
| details | jsonb | | |
| dedupe_key | text | ✓ | used by alerting to correlate |

Indexes: `ix_event__occurred (site_id, occurred_at DESC)`; `ix_event__entity (entity_type, entity_id, occurred_at DESC)`; `ix_event__device (device_id, occurred_at DESC)`; `ix_event__type (type, occurred_at DESC)`.

### 4.15 Alerting and notification (M3)

**`alert_rule`** — Owner: `alerting`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | ✓ | NULL = all sites |
| name | text | | `ux_alert_rule__name WHERE deleted_at IS NULL` |
| enabled | boolean | | |
| kind | text | | CHECK in (`metric_threshold`,`state`,`event_match`,`absence`) |
| selector | jsonb | | which entities: `{"entity_type":"interface","tags":["uplink"],"device_ids":[…]}` |
| condition | jsonb | | kind-specific, JSON-schema validated (e.g. `{"metric":"iface.in_util_pct","op":">","value":90}`) |
| for_duration | interval | | default `0`; must hold this long before firing |
| severity | text | | same CHECK as `event.severity` |
| renotify_interval | interval | ✓ | |
| auto_resolve | boolean | | default true |
| created_by | uuid | ✓ | |
| deleted_at | timestamptz | ✓ | |

**`alert`** — Owner: `alerting`. An alert instance (rule × entity). Not partitioned (bounded by state; resolved rows deleted after 180 days).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| site_id | uuid | | |
| alert_rule_id | uuid | | FK `alert_rule` |
| entity_type / entity_id | text / uuid | | |
| state | text | | CHECK in (`pending`,`firing`,`resolved`) |
| severity | text | | |
| started_at | timestamptz | | |
| firing_at | timestamptz | ✓ | |
| resolved_at | timestamptz | ✓ | |
| acknowledged_by | uuid | ✓ | FK `app_user` |
| acknowledged_at | timestamptz | ✓ | |
| suppressed_by_window_id | uuid | ✓ | FK `maintenance_window` |
| last_value | jsonb | ✓ | |
| trigger_event_id | uuid | ✓ | soft ref |

Indexes: `ux_alert__active (alert_rule_id, entity_type, entity_id) WHERE state <> 'resolved'` (one active alert per rule/entity); `ix_alert__state (site_id, state, severity, started_at DESC)`; `ix_alert__resolved (resolved_at) WHERE state = 'resolved'`.

**`maintenance_window`** — Owner: `alerting`. `id`, `site_id NULL`, `name`, `selector jsonb`, `starts_at`, `ends_at` (CHECK `ends_at > starts_at`), `recurrence text NULL` (RRULE), `created_by`, `deleted_at`; `ix (starts_at, ends_at) WHERE deleted_at IS NULL`.

**`notification_channel`** — Owner: `notify`.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| name | text | | `ux … WHERE deleted_at IS NULL` |
| kind | text | | CHECK in (`email`,`telegram`,`webhook`) |
| config | jsonb | | non-secret: recipients, chat id, URL, headers allow-list |
| vault_entry_id | uuid | ✓ | FK (`notification_secret`: SMTP password, bot token, webhook HMAC secret) |
| enabled | boolean | | |
| min_severity | text | | |
| deleted_at | timestamptz | ✓ | |

**`alert_rule_channel`** — `(alert_rule_id FK CASCADE, notification_channel_id FK)`, PK on both.

**`notification`** — Owner: `notify`. Delivery log (and retry state; actual sending runs as `notify.deliver` job runs).

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK |
| alert_id | uuid | ✓ | FK `alert` ON DELETE SET NULL |
| notification_channel_id | uuid | | FK |
| reason | text | | CHECK in (`firing`,`resolved`,`renotify`,`test`) |
| status | text | | CHECK in (`pending`,`sent`,`failed`,`dropped`) |
| attempts | smallint | | |
| next_attempt_at | timestamptz | ✓ | |
| sent_at | timestamptz | ✓ | |
| error | text | ✓ | |

Indexes: `ix_notification__pending (next_attempt_at) WHERE status = 'pending'`; `ix_notification__alert (alert_id)`.

### 4.16 History

**`change_record`** — Owner: `history`. Partitioned **monthly** by `changed_at`; retention 13 months.

| Column | Type | N | Notes |
|---|---|---|---|
| id | uuid | | PK `(id, changed_at)` |
| changed_at | timestamptz | | |
| site_id | uuid | | |
| entity_type | text | | `device`, `interface`, `address_assignment`, `vlan`, `interface_vlan`, `topology_link`, `device_identifier`, `endpoint`, `discovery_scope`, … |
| entity_id | uuid | | |
| op | text | | CHECK in (`create`,`update`,`delete`,`restore`,`absent`,`merge`,`split`,`unmerge`) |
| changes | jsonb | | `{"os_version":["17.6.4","17.9.1"]}` |
| cause_type | text | | CHECK in (`observation`,`user`,`reconciler`,`system`,`retention`) |
| cause_id | uuid | ✓ | observation id / user id / device_merge id |
| job_run_id | uuid | ✓ | |
| collector_id | uuid | ✓ | |

Indexes: `ix_change_record__entity (entity_type, entity_id, changed_at DESC)`; `ix_change_record__site_time (site_id, changed_at DESC)` (change feed).
Written in the **same transaction** as the state change it describes (by the owning module's repository through a shared `history.Recorder`), so history cannot drift from state.

### 4.17 Time-series and metric tables

#### 4.17.1 Design choices

1. **Typed wide tables per metric family**, not one EAV table. An interface poll yields one row with six values rather than six rows; this cuts row overhead (~28 bytes header + item pointer per row) and index entries by ~5× (§6.3). Families with fixed shape: `availability`, `iface`, `health`. Plugin-defined metrics go to a **generic** family keyed by `metric_series`.
2. **Rates, not counters.** The poller converts SNMP counters (`ifHCInOctets` etc.) to per-second rates, handling 32/64-bit wrap and `sysUpTime` resets; the last counter values live in memory and in `metric_counter_state` (small, upserted) so a restart does not lose one interval.
3. **`real` (float4)** values: 7 significant digits are enough for bps, percentages and error rates; halves value storage vs `double precision`.
4. **Raw: daily partitions, 30 days. Rollup: hourly, monthly partitions, 13 months.** Rollups store `avg`, `max` (and `min` where useful) plus `samples`.
5. **No uuid surrogate**; PK `(entity_id, ts)` serves "series for entity X over a range", the dominant query. A BRIN index on `ts` serves partition-wide scans (rollup job, "top N interfaces in the last hour").

#### 4.17.2 Tables

**`metric_availability_raw`** — partitioned daily by `ts`.

| Column | Type | Notes |
|---|---|---|
| device_id | uuid | (soft ref; no FK on partitioned metric tables) |
| ts | timestamptz | |
| collector_num | smallint | ADR-012 compact attribution |
| method | smallint | 1 = ICMP, 2 = TCP, 3 = SNMP |
| is_up | boolean | |
| rtt_ms | real | NULL if down |
| loss_pct | real | |

PK `(device_id, ts)`; BRIN `(ts)`.

**`metric_iface_raw`** — partitioned daily by `ts`. One row per monitored interface per poll.

| Column | Type | Notes |
|---|---|---|
| interface_id | uuid | |
| ts | timestamptz | |
| collector_num | smallint | |
| oper_up | boolean | status at poll time (state *changes* also emit events) |
| in_bps, out_bps | real | |
| in_util_pct, out_util_pct | real | computed with the speed at poll time (speed changes are not retroactive) |
| in_errors_ps, out_errors_ps | real | |
| in_discards_ps, out_discards_ps | real | |

PK `(interface_id, ts)`; BRIN `(ts)`.

**`metric_health_raw`** — partitioned daily by `ts`.

| Column | Type | Notes |
|---|---|---|
| device_id | uuid | |
| ts | timestamptz | |
| collector_num | smallint | |
| cpu_pct | real | max across CPUs; per-CPU detail via generic family |
| mem_used_pct | real | |
| temp_c | real | max sensor |
| poe_used_w / poe_budget_w | real | |
| uptime_s | bigint | |

PK `(device_id, ts)`; BRIN `(ts)`.

**`metric_series`** + **`metric_generic_raw`** — plugin/extra metrics.
- `metric_series`: `id bigint GENERATED ALWAYS AS IDENTITY PK`, `site_id uuid`, `entity_type text`, `entity_id uuid`, `name text` (e.g. `ups.battery_pct`), `unit text` (UCUM-ish: `%`, `W`, `Cel`, `bit/s`), `labels jsonb` (small, e.g. `{"psu":"2"}`), `labels_hash bytea`, `source text`; `ux_metric_series (entity_type, entity_id, name, labels_hash)`; `ix (site_id, name)`. Cardinality cap per plugin (default 5,000 series) enforced on create.
- `metric_generic_raw`: `series_id bigint`, `ts timestamptz`, `collector_num smallint`, `value double precision`; PK `(series_id, ts)`; daily partitions.

**Rollups** — `metric_availability_1h`, `metric_iface_1h`, `metric_health_1h`, `metric_generic_1h`, partitioned **monthly** by `bucket`:

| Table | Columns (besides `entity_id`, `bucket timestamptz`, `samples smallint`) |
|---|---|
| `metric_availability_1h` | `up_pct real`, `rtt_avg_ms real`, `rtt_max_ms real`, `loss_avg_pct real` |
| `metric_iface_1h` | `up_pct real`, `{in,out}_bps_{avg,max} real`, `{in,out}_util_pct_{avg,max} real`, `{in,out}_errors_ps_{avg,max} real`, `{in,out}_discards_ps_{avg,max} real` |
| `metric_health_1h` | `{cpu_pct,mem_used_pct,temp_c,poe_used_w}_{avg,max} real`, `uptime_s_last bigint` |
| `metric_generic_1h` | `min double precision`, `max double precision`, `avg double precision`, `last double precision` |

PK `(entity_id|series_id, bucket)`; BRIN `(bucket)`. Note: 95th-percentile bandwidth billing needs raw data and is therefore limited to 30 days (OQ-5).

**`metric_rollup_state`** — `(family text PK, rolled_through timestamptz)` watermark.
**`metric_counter_state`** — `(interface_id uuid, counter text, value numeric(20,0), sampled_at timestamptz, sys_uptime bigint)`, PK `(interface_id, counter)`; not partitioned (one row per counter).

#### 4.17.3 Rollup and retention process
- The `maintenance.rollup` job runs every 5 minutes; for each family it aggregates whole hours `> rolled_through - 2 h` and `< date_trunc('hour', now())` with `INSERT … SELECT … GROUP BY entity_id, date_trunc('hour', ts) ON CONFLICT (entity_id, bucket) DO UPDATE`. Re-rolling the last 2 hours absorbs late samples from buffered collectors; buffered data older than that is rolled up when it arrives (the writer marks the affected hour dirty in `metric_rollup_dirty (family, bucket)`).
- `maintenance.partitions` creates/drops partitions (§3.8). Raw partitions older than 30 days are dropped **only if** the rollup watermark has passed their end (safety check), else the drop is deferred and an event raised.

#### 4.17.4 `MetricStore` interface boundary

Only the `metrics` module touches `metric_*` tables. Everyone else (poller, alerting, dashboards API, reports) uses this Go interface (package `internal/metrics`):

```go
// MetricStore is the only access path to time-series data (ADR-003).
// A future TSDB-backed implementation must satisfy the same contract tests.
type MetricStore interface {
    // Writes are batched and idempotent on (entity, ts): a duplicate sample is ignored.
    WriteAvailability(ctx context.Context, s []AvailabilitySample) error
    WriteInterface(ctx context.Context, s []InterfaceSample) error
    WriteHealth(ctx context.Context, s []HealthSample) error
    WriteGeneric(ctx context.Context, s []GenericSample) error // resolves/creates metric_series

    // Query returns one series per (entity, field). The store picks raw or 1h rollup
    // from the range and Step (raw if range ≤ 48 h and step < 1 h, else rollup),
    // and reports which one it used in Result.Resolution.
    Query(ctx context.Context, q Query) (Result, error)

    // Latest returns the newest sample per entity for the given family/fields (dashboards, alert eval).
    Latest(ctx context.Context, family Family, entityIDs []uuid.UUID, fields []string) (map[uuid.UUID]Sample, error)

    // TopN serves "top interfaces by utilization in the last X".
    TopN(ctx context.Context, q TopNQuery) ([]Ranked, error)

    // Maintenance hooks invoked by scheduler jobs.
    Rollup(ctx context.Context, now time.Time) error
    EnsurePartitions(ctx context.Context, now time.Time) error
    ApplyRetention(ctx context.Context, now time.Time, p RetentionPolicy) (Dropped, error)
}

type Query struct {
    Family    Family      // availability | iface | health | generic
    EntityIDs []uuid.UUID // or SeriesIDs for generic
    Fields    []string    // e.g. "in_bps", "out_util_pct"
    From, To  time.Time
    Step      time.Duration // 0 = native resolution
    Agg       Agg           // avg | max | min | last
}
```

Boundary rules: no SQL joins from other modules into `metric_*`; dashboards that need names join in Go (or through an API composition layer) after fetching series by id. The interface contains no PostgreSQL types, so a VictoriaMetrics/Timescale implementation can be swapped in for tier M (ADR-003) behind the same contract test suite.

### 4.18 Migration conventions

- **Tool:** a small in-house runner (`internal/platform/db/migrate`) or `pressly/goose` (MIT) in SQL-only mode — chosen by the M1 card (G1 dependency review if goose). Migrations are **embedded** in the binary (`go:embed`) and applied by `onm-server` at start-up under `pg_advisory_lock(<constant>)`; other replicas wait. A `--migrate-only` flag exists for controlled upgrades.
- **Files:** `internal/platform/db/migrations/NNNN_<module>_<slug>.sql` — 4-digit, monotonically increasing, **forward-only** in production. Each file has `-- +migrate Up` and an optional `-- +migrate Down` used only in dev/test. Numbers are allocated by the Planner when cards are created (AGENT_WORKFLOW §4.2), so parallel cards never collide.
- **Ledger:** `onm.schema_migration (version int PK, name text, checksum bytea, applied_at timestamptz, duration_ms int)`. A changed checksum of an applied migration aborts start-up.
- **Rules:**
  1. Never edit a merged migration; add a new one.
  2. One transaction per migration, except `CREATE INDEX CONCURRENTLY` files, which are marked `-- +migrate NoTransaction` and contain only that statement.
  3. **Expand → migrate → contract** for any rename/type change across releases: add the new column, dual-write, backfill in batches (a job, not the migration), switch reads, drop the old column in a later release.
  4. Adding a CHECK/FK on a large table uses `NOT VALID` then `VALIDATE CONSTRAINT` in a separate migration.
  5. Migrations create partitioned **parents** only; dated partitions come from the partition manager.
  6. Every table and non-obvious column gets `COMMENT ON` (used for generated schema docs).
  7. Every migration PR is **gate G1** (AGENT_WORKFLOW §3) and must pass the schema test suite (§8).
  8. Seeds (roles, capabilities, built-in site/collector, OUI data) are idempotent `INSERT … ON CONFLICT DO NOTHING` migrations; OUI updates ship as data files loaded by a maintenance job, not migrations.
- **DB roles:** `onm_owner` (owns objects, runs migrations), `onm_app` (DML; no DDL; `INSERT/SELECT` only on `audit_record`), `onm_maint` (partition create/drop, retention purge), `onm_readonly` (optional, for BI/backup checks). The server connects as `onm_app` for normal work and as `onm_owner`/`onm_maint` only in the migration and partition-manager code paths (separate pools).

### 4.19 ER diagrams

Inventory, identity, sightings and topology:

```mermaid
erDiagram
    SITE ||--o{ LOCATION : contains
    SITE ||--o{ COLLECTOR : runs
    SITE ||--o{ DEVICE : contains
    LOCATION |o--o{ DEVICE : houses
    DEVICE ||--o{ DEVICE_COMPONENT : has
    DEVICE ||--o{ INTERFACE : has
    INTERFACE |o--o{ INTERFACE : "parent (LAG/subif)"
    INTERFACE ||--o{ ADDRESS_ASSIGNMENT : "configured with"
    IP_ADDRESS ||--o{ ADDRESS_ASSIGNMENT : "assigned via"
    SITE ||--o{ VLAN : defines
    DEVICE ||--o{ DEVICE_VLAN : carries
    VLAN ||--o{ DEVICE_VLAN : "defined on"
    INTERFACE ||--o{ INTERFACE_VLAN : member
    VLAN ||--o{ INTERFACE_VLAN : includes
    IP_PREFIX }o--o| VLAN : "mapped to"
    DEVICE ||--o{ DEVICE_IDENTIFIER : "identified by"
    DEVICE ||--o{ MERGE_CANDIDATE : "candidate A/B"
    DEVICE ||--o{ DEVICE_MERGE : "survivor/merged"
    MERGE_CANDIDATE |o--o| DEVICE_MERGE : "accepted as"
    DEVICE ||--o{ FDB_ENTRY : learns
    INTERFACE |o--o{ FDB_ENTRY : "learned on"
    DEVICE ||--o{ ARP_ENTRY : resolves
    DEVICE ||--o{ NEIGHBOR : reports
    INTERFACE |o--o{ NEIGHBOR : "local port"
    NEIGHBOR }o--o| DEVICE : "resolved remote"
    INTERFACE ||--o{ TOPOLOGY_LINK : "end A/B"
    IP_PREFIX |o--o{ TOPOLOGY_LINK : "L3 link"
    SITE ||--o{ ENDPOINT : sees
    ENDPOINT ||--o{ ENDPOINT_ATTACHMENT : "plugged into"
    INTERFACE ||--o{ ENDPOINT_ATTACHMENT : hosts
    ENDPOINT |o--o| DEVICE : "promoted to"
    DEVICE ||--o{ CONFIG_SNAPSHOT : "backed up as"
    CONFIG_BLOB ||--o{ CONFIG_SNAPSHOT : content
    DEVICE ||--o{ DEVICE_CAPABILITY : supports
    CAPABILITY ||--o{ DEVICE_CAPABILITY : ""
    PLUGIN ||--o{ PLUGIN_CAPABILITY : declares
    CAPABILITY ||--o{ PLUGIN_CAPABILITY : ""
    PLUGIN |o--o{ DEVICE_CAPABILITY : provides
```

Operations, security, discovery and alerting:

```mermaid
erDiagram
    APP_USER ||--o{ USER_ROLE : has
    ROLE ||--o{ USER_ROLE : grants
    APP_USER ||--o{ USER_SESSION : "logs in"
    APP_USER ||--o{ API_TOKEN : owns
    APP_USER ||--o{ AUTH_IDENTITY : "OIDC"
    SITE ||--o{ DISCOVERY_SCOPE : authorizes
    DISCOVERY_SCOPE ||--|{ DISCOVERY_SCOPE_RANGE : "include/exclude"
    DISCOVERY_SCOPE ||--o{ DISCOVERY_SCOPE_CREDENTIAL : tries
    CREDENTIAL_PROFILE ||--o{ DISCOVERY_SCOPE_CREDENTIAL : ""
    CREDENTIAL_PROFILE }o--|| VAULT_ENTRY : "secret in"
    DEVICE ||--o{ DEVICE_CREDENTIAL : "works with"
    CREDENTIAL_PROFILE ||--o{ DEVICE_CREDENTIAL : ""
    SITE ||--o{ JOB : schedules
    JOB |o--o{ JOB_RUN : executes
    COLLECTOR ||--o{ JOB_RUN : "runs on"
    JOB_RUN ||..o{ OBSERVATION : "produces (soft)"
    COLLECTOR ||..o{ OBSERVATION : "reports (soft)"
    ALERT_RULE ||--o{ ALERT : raises
    ALERT_RULE ||--o{ ALERT_RULE_CHANNEL : notifies
    NOTIFICATION_CHANNEL ||--o{ ALERT_RULE_CHANNEL : ""
    NOTIFICATION_CHANNEL }o--o| VAULT_ENTRY : "secret in"
    ALERT |o--o{ NOTIFICATION : "delivered as"
    NOTIFICATION_CHANNEL ||--o{ NOTIFICATION : ""
    MAINTENANCE_WINDOW |o--o{ ALERT : suppresses
    EVENT ||..o| ALERT : "triggers (soft)"
    APP_USER ||..o{ AUDIT_RECORD : "acts (soft)"
    SITE ||--o{ COLLECTOR_ENROLLMENT : issues
```

Dotted lines are soft references into partitioned tables (no FK). Metric tables are not drawn: they reference `device`/`interface`/`metric_series` by id only and are reachable solely through `MetricStore`.

## 5. Security and safety

- **Secrets** exist only in `vault_entry.ciphertext` / `config_blob.unredacted_ciphertext`, envelope-encrypted with a master key held outside the database (ADR-008). `credential_profile.params`, `notification_channel.config`, `plugin.config`, `audit_record.details`, `job_run.error`, `observation.payload` and `snmp_trap` must never contain secrets; the writer for each applies a redaction filter and a test feeds known secret patterns through it (AC-7). SNMPv2c communities in received traps are not stored.
- **Tokens and sessions** are stored as SHA-256 hashes only; passwords as Argon2id PHC strings.
- **Collection scope:** `discovery_scope` + `discovery_scope_range` is the allow-list; enabling a scope requires `authorized_by`. The collector checks every target against the GiST index before probing. Rate and concurrency limits are columns, so they are auditable and changes are audited.
- **Audit:** `audit_record` is append-only for `onm_app`; credential decrypts, merges/splits, rule and scope changes, purges and partition drops are audited.
- **Read-only guarantee:** no table in this spec stores a pending device write. `capability.is_write` rows are seeded but cannot be enabled before M6 (enforced by the plugin host, tested).
- **Least privilege:** separate DB roles (§4.18); the application role cannot run DDL.
- **Backup:** `pg_dump` + master key backed up separately (ADR-008); the restore runbook (M1) must verify that the vault decrypts after restore.

## 6. Non-functional requirements

### 6.1 Query targets (tier S, warm cache)
| Query | Served by | Target |
|---|---|---|
| Device list page (50 rows, filters, sort by name/last_seen) | `ix_device__site`, trigram index | p95 ≤ 50 ms DB time (API p95 ≤ 300 ms, PRD) |
| "Where is MAC X / IP Y" | `ix_fdb_entry__mac`, `ix_arp_entry__ip`, `ux_endpoint__site_mac` | ≤ 20 ms |
| Reconciler identifier lookup | `ix_device_identifier__lookup` | ≤ 2 ms per lookup |
| Topology map load (300 devices) | `ix_topology_link__site` | ≤ 100 ms |
| Interface traffic 24 h (raw) / 30 d (rollup) | `metric_iface_raw` / `_1h` PK | ≤ 50 ms / ≤ 100 ms |
| Is address in an authorized scope | GiST on `discovery_scope_range.network` | ≤ 1 ms |
| Dequeue next job run | `ix_job_run__dequeue` | ≤ 5 ms |

### 6.2 Write load
Tier S: ~36 metric rows/s on average (9,000 interfaces / 300 s + availability 5/s + health 1/s), written with `COPY` or multi-row `INSERT` in batches of ≤ 5,000. Tier M: ~120 rows/s. Both are far below single-node PostgreSQL limits; the constraint is disk, not throughput.

### 6.3 Disk-size estimate

**Method.** Per-row size = 24 B tuple header + 4 B line pointer + aligned data; b-tree entry ≈ 8 B header + key + 4 B pointer, at ~70 % leaf fill for keys that do not arrive in order (uuid-leading PKs), ~90 % for time-ordered ones. TOAST compression on jsonb assumed ~3:1. Results rounded; treat as ±50 %. **Assumptions:** 60 % of interfaces are monitored (`is_monitored`), 5-min interface/health polling, 60-s availability, all PRD retentions at defaults.

| Item | Bytes/row (data + indexes) | Tier S rows | Tier S size | Tier M size |
|---|---|---|---|---|
| `metric_iface_raw` (9,000 / 30,000 ifaces × 288/day × 30 d) | ~135 | 78 M | **10.5 GB** | **35 GB** |
| `metric_iface_1h` (× 24/day × 395 d) | ~160 | 85 M | **13.6 GB** | **45 GB** |
| `metric_availability_raw` (300 / 1,000 dev × 1,440/day × 30 d) | ~105 | 13 M | 1.4 GB | 4.5 GB |
| `metric_health_raw` + all `_1h` for availability/health | — | — | 1.1 GB | 3.7 GB |
| Generic plugin metrics (allowance) | — | — | 1.0 GB | 3.0 GB |
| `observation` (≈150 MB/day S, 500 MB/day M after dedupe stubs and TOAST, 14 d) | — | — | 2.1 GB | 7.0 GB |
| `syslog_message` + `snmp_trap` (assume 100 k / 330 k msgs/day, 30 d) | ~350 | 3 M | 1.0 GB | 3.5 GB |
| `event` (assume 20 k / 65 k per day, 180 d) | ~400 | 3.6 M | 1.4 GB | 4.7 GB |
| `change_record` (assume 5 k / 16 k per day, 13 mo) | ~400 | 2 M | 0.8 GB | 2.6 GB |
| Sightings: FDB, ARP, neighbour, assignments, attachments (90 d of closed intervals) | ~250 | 2 M | 0.5 GB | 1.7 GB |
| `audit_record` (2 k/day, 13 mo) | ~500 | 0.8 M | 0.4 GB | 0.5 GB |
| Config snapshots (90 versions × 15 KB compressed, upper bound) | — | 27 k | 0.4 GB | 1.4 GB |
| Inventory, jobs, alerts, identity, everything else | — | — | 0.5 GB | 1.5 GB |
| **Subtotal** | | | **≈ 35 GB** | **≈ 114 GB** |
| + 30 % for bloat, free space, the extra pre-created partitions | | | 10.5 GB | 34 GB |
| + WAL (`max_wal_size` 2 GB S / 4 GB M) | | | 2 GB | 4 GB |
| **Total on disk** | | | **≈ 47 GB of 100 GB** | **≈ 152 GB of 250 GB** |

Observations:
- **Hourly rollups kept 13 months are the largest single item** (~40 % of the total). Keeping 1 h rollups for 90 days plus a **daily** rollup for 13 months would cut `metric_iface_1h` from 13.6 → ~3.5 GB (S) and 45 → ~11.5 GB (M). Proposed as OQ-1; the PRD default is kept until the owner decides.
- **1-minute interface polling** (PRD option for ≤ 100 devices): ~3,000 interfaces × 1,440/day × 30 d ≈ +17 GB raw. The UI must show the projected disk impact before enabling it.
- Tier S leaves room for one local compressed `pg_dump` (~25–35 % of data size) on the same 100 GB disk; tier M should back up off-host.
- The estimate must be validated by the M3 tier-S load test (AC-14); the disk usage per table is exposed as a Prometheus metric (`onm_db_table_bytes{table}`).

### 6.4 Observability
`onm_db_table_bytes`, `onm_partition_count{parent}`, `onm_partition_drop_total`, `onm_metric_write_rows_total{family}`, `onm_metric_rejected_total{reason}`, `onm_rollup_lag_seconds{family}`, `onm_job_queue_depth{kind,status}`, `onm_retention_deleted_rows_total{table}`.

## 7. Acceptance criteria

- [ ] **AC-1** Every table in §4 exists in migrations with the listed columns, types, NOT NULL-ness, CHECKs, FKs and indexes; a schema test compares `information_schema`/`pg_indexes` against a checked-in expected-schema snapshot generated from this spec.
- [ ] **AC-2** All primary keys of non-metric tables are `uuid`; an application-generated v7 uuid round-trips and sorts by creation time in a test.
- [ ] **AC-3** No column stores an IP as a device key: `device.id` is uuid; a test inserts two devices with the same `mgmt_ip` and succeeds.
- [ ] **AC-4** Partial unique indexes allow re-creating a soft-deleted `site`/`credential_profile`/`discovery_scope` with the same name, and allow a new open sighting after the previous interval is closed.
- [ ] **AC-5** Every observed table (`observation`, sightings, `syslog_message`, `snmp_trap`, `job_run`, `config_snapshot`) has `site_id` and `collector_id` NOT NULL; metric rows have `collector_num`. Verified by a catalogue query in the schema test.
- [ ] **AC-6** The partition manager creates daily partitions 3 days ahead and monthly partitions 2 months ahead, is idempotent across two concurrent server instances, and drops only expired partitions; raw metric partitions are not dropped before the rollup watermark passes them.
- [ ] **AC-7** Secrets never persist outside `vault_entry`/`config_blob.unredacted_ciphertext`: a test creates SNMPv3, SSH and webhook credentials and greps a full `pg_dump --data-only` for the plaintext values — zero matches.
- [ ] **AC-8** `onm_app` cannot `UPDATE`, `DELETE` or `TRUNCATE` `audit_record`, and cannot run DDL.
- [ ] **AC-9** Repository tests reject a row whose `site_id` differs from its parent's (`interface` vs `device`, sightings vs `device`).
- [ ] **AC-10** A change to `device.os_version` through the inventory repository writes exactly one `change_record` in the same transaction; a rolled-back transaction leaves neither.
- [ ] **AC-11** An accepted merge sets `merged_into_id` + `deleted_at`, records `device_merge.moved`, and reverting it restores the pre-merge row sets exactly (golden fixture).
- [ ] **AC-12** Enabling a plugin capability with `is_write = true` is rejected (until M6).
- [ ] **AC-13** `MetricStore` contract tests (write, idempotent duplicate, query raw vs rollup selection, latest, top-N, rollup with late data, retention) pass against the PostgreSQL implementation.
- [ ] **AC-14** (M3) Tier-S synthetic load for 3 days of simulated data, extrapolated, stays within ±50 % of §6.3; deviations update this spec.
- [ ] **AC-15** Migrations apply from empty and re-apply as a no-op; altering an applied migration's file aborts start-up with a clear error.

## 8. Test plan

- **Schema tests** (`go test ./internal/platform/db/...`, PostgreSQL 16 via testcontainers in CI): apply all migrations to an empty DB, compare the catalogue against the expected snapshot (AC-1, AC-5), check roles/grants (AC-8), re-apply idempotency and checksum guard (AC-15).
- **Repository integration tests** per module against PostgreSQL: soft delete & partial uniques (AC-4), site consistency (AC-9), history-in-transaction (AC-10), sighting interval open/bump/close/reopen, dequeue with `SKIP LOCKED` under 8 concurrent workers (no double execution), lease expiry re-queue.
- **Identity fixtures** (with SPEC-002): duplicates via several IPs, LLDP-only neighbour, stacked switch, VRRP virtual IP, MAC change, VM; merge and unmerge round-trip (AC-11).
- **MetricStore contract suite** (AC-13), reusable by any future TSDB implementation; partition manager tests with a fake clock across month boundaries and DST in the site timezone (AC-6).
- **Secret leak test** (AC-7) with `pg_dump`.
- **Load/size test** (M3, AC-14): generator that writes tier-S volumes with realistic churn, then measures `pg_total_relation_size` per table.
- **Fixtures needed:** SNMP simulator walks for 3 vendors (system, IF-MIB, IP-MIB, Q-BRIDGE, LLDP, CDP, ENTITY), golden identity fixtures (SPEC-002), sample plugin output per observation kind (SPEC-003), redaction samples.

## 9. Work breakdown (proposed task cards)

Migration numbers are pre-allocated per card to avoid collisions (§4.18). All migration cards are **G1**; non-migration code inside the approved schema is G0. Each card owns its migration file(s) plus its module's `store/` package.

### M1 — walking skeleton

| Card | Summary | Owns paths | Depends on |
|---|---|---|---|
| CARD-M1-DB-01 | Migration runner (advisory lock, ledger, checksum guard, NoTransaction support), `0001_platform_init.sql` (schema `onm`, extensions, DB roles, `uuid_v7()` helper, `setting`), testcontainers harness, expected-schema snapshot tool | `internal/platform/db/migrate/`, `internal/platform/db/testdb/`, `internal/platform/db/migrations/0001_*`, `tools/schemasnap/` | SPEC-001 approved |
| CARD-M1-DB-02 | Partition manager (create ahead, drop expired, advisory lock, metrics) with fake-clock tests | `internal/platform/partman/` | DB-01 |
| CARD-M1-DB-03 | `site`, `location`, `collector` (+ seed site #1 / built-in collector #1) | `migrations/0002_*`, `internal/inventory/store/site*.go`, `internal/collector/store/` | DB-01 |
| CARD-M1-DB-04 | Auth tables: `app_user`, `role` (seed), `user_role`, `user_session`, `api_token`, `auth_identity` | `migrations/0003_*`, `internal/auth/store/` | DB-01, SPEC-004 |
| CARD-M1-DB-05 | `audit_record` (partitioned, grants) + `audit.Writer` with redaction | `migrations/0004_*`, `internal/audit/` | DB-01, DB-02 |
| CARD-M1-DB-06 | `vault_entry` storage + envelope encryption (crypto per SPEC-004), secret-leak test | `migrations/0005_*`, `internal/vault/` | DB-01, DB-05, SPEC-004 |
| CARD-M1-DB-07 | `job`, `job_run` queue (dequeue, lease, retry, dedupe) + retention of finished runs | `migrations/0006_*`, `internal/scheduler/store/` | DB-03 |
| CARD-M1-DB-08 | `change_record` (partitioned) + `history.Recorder` used inside repository transactions | `migrations/0007_*`, `internal/history/` | DB-02 |

### M2 — discovery, inventory, topology

| Card | Summary | Owns paths | Depends on |
|---|---|---|---|
| CARD-M2-DB-10 | Discovery: `credential_profile`, `discovery_scope`, `discovery_scope_range` (GiST), `discovery_scope_credential` + scope-check function | `migrations/0010_*`, `internal/discovery/store/` | DB-03, DB-06 |
| CARD-M2-DB-11 | Inventory core: `device`, `device_component`, `interface`, `ip_address`, `address_assignment`, `vlan`, `device_vlan`, `interface_vlan` + sighting-interval helper | `migrations/0011_*`, `internal/inventory/store/` (except `site*.go`) | DB-03, DB-08 |
| CARD-M2-DB-12 | `observation` (partitioned, dedupe stubs) + ingest writer | `migrations/0012_*`, `internal/ingest/store/` | DB-02, SPEC-003 |
| CARD-M2-DB-13 | Identity: `device_identifier`, `merge_candidate`, `device_merge` + merge/unmerge repository | `migrations/0013_*`, `internal/identity/store/` | DB-11, SPEC-002 |
| CARD-M2-DB-14 | Sightings: `fdb_entry`, `arp_entry`, `neighbor` | `migrations/0014_*`, `internal/l2l3/store/` | DB-11 |
| CARD-M2-DB-15 | Endpoints: `endpoint`, `endpoint_attachment`, `oui_vendor` + OUI loader | `migrations/0015_*`, `internal/endpoints/store/`, `data/oui/` | DB-14 |
| CARD-M2-DB-16 | Topology: `topology_link`, `ip_prefix` | `migrations/0016_*`, `internal/topology/store/` | DB-14 |
| CARD-M2-DB-17 | Plugins/capabilities: `plugin`, `capability` (seed), `plugin_capability`, `device_capability`, `device_credential` | `migrations/0017_*`, `internal/pluginhost/store/` | DB-11, SPEC-003 |
| CARD-M2-DB-18 | Retention worker for non-partitioned tables (batched deletes, audited) | `internal/platform/retention/` | DB-07, DB-14, DB-15 |

Later milestones (cards created when those milestones are planned): **M3** — `MetricStore` + metric families + rollups (`migrations/0030_*`, `internal/metrics/`), `syslog_message`/`snmp_trap`/`event`, `alert_rule`/`alert`/`maintenance_window`, `notification_channel`/`notification`, load/size test (AC-14). **M4** — `config_blob`/`config_snapshot`. **M5** — `collector_enrollment`, per-site role enforcement.

Parallelism: after DB-01, cards DB-02…DB-08 touch disjoint paths and can run in parallel except where listed; in M2, DB-10/11/12 can start together, then 13/14/17, then 15/16, then 18.

## 10. Risks and open questions

### Assumptions (to be confirmed by sibling specs)
| ID | Assumption | Confirmed by |
|---|---|---|
| A-1 | Identifier kinds and strength classes as in `device_identifier.kind`/`strength`. | SPEC-002 |
| A-2 | Merge candidate states `open/accepted/rejected/superseded/expired` and reasons as listed; merges are reversible through `device_merge.moved`. | SPEC-002 |
| A-3 | Endpoints are keyed by `(site_id, mac)`; randomized MACs are flagged, not merged. | SPEC-002 |
| A-4 | Observation `kind` list and `schema_version` per kind; plugin output is one message per device × kind × run with an `identifiers` block. | SPEC-003 |
| A-5 | Manifest fields (key, semver, protocol range, capabilities with match rules, config schema) map to `plugin`/`plugin_capability`. | SPEC-003 |
| A-6 | `job_run` is our own queue; no external queue library schema. | Owner (OQ-4) |
| A-7 | Audit hash chain (`prev_hash`) optional; vault algorithm, KEK derivation and token hashing as described. | SPEC-004 |
| A-8 | One L2 domain per site in v1 (`vlan.l2_domain = ''`). | Topology work in M2 |

### Open questions for the owner
| ID | Question | Recommendation |
|---|---|---|
| OQ-1 | Keep **hourly** rollups for 13 months (PRD), or hourly for 90 days + **daily** for 13 months? | Hourly 90 d + daily 13 mo: saves ~10 GB (S) / ~33 GB (M) with no loss for monthly/yearly reports. Needs a PRD §4 change. |
| OQ-2 | Observation retention default 14 days (PRD has none)? | 14 days, configurable 7–30. Long-term "why" comes from `change_record`. |
| OQ-3 | Audit retention: PRD says "1 year minimum"; partitions are monthly. | Default 13 months so a full year is always present. |
| OQ-4 | Own `job_run` queue vs adopting River (MPL-2.0, its own tables). | Own queue: ~300 lines, no weak-copyleft dependency, same table serves the API's job history. |
| OQ-5 | 95th-percentile bandwidth reports need raw data → limited to 30 days. Acceptable for v1? | Yes; add a monthly p95 rollup later if SI customers ask. |
| OQ-6 | Syslog full-text search in v1? | No; filter by device/severity/time only. Add a `tsvector` GIN index later if needed (+~40 % syslog size). |
| OQ-7 | Single `onm` schema vs one PostgreSQL schema per module. | Single schema now; module ownership via conventions and repository boundaries. |

### Risks
- **Disk estimate uncertainty (±50 %)**, especially syslog volume and observation payload sizes. Mitigation: per-table size metrics, the M3 load test (AC-14), retention settings exposed in the UI with projected size.
- **UUID keys in metric tables** cost ~8 bytes/row vs a bigint surrogate (~6 % of raw metric size). Accepted for simplicity; revisit only if AC-14 shows disk pressure.
- **Partition manager failure** blocks writes (no default partition). Mitigation: 3-day lead time, alert on `onm_partition_count` below expected, start-up check.
- **Reconciler churn** could create many `change_record`/`merge_candidate` rows if SPEC-002 thresholds are poorly tuned. Mitigation: golden fixtures before acceptance (ADR-013); rate-limit merge-candidate creation per device.
- **Schema drift vs SPEC-002/003.** Mitigation: assumptions A-1…A-5 are isolated to CHECK lists and jsonb payloads, so aligning them is a small migration before M2 cards start.
