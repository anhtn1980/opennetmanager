### Added
- Settings handlers (CARD-M1-37): `listSettings` and `getSetting` for `settings.read` (operators and administrators), `updateSetting` for `settings.manage` (administrators). Internal keys (`setup.*`, `instance.id`) are neither listed nor readable nor writable and answer `404`. `listSettings` takes a `prefix` filter. Each setting carries its value, default and JSON schema.
- `updateSetting` validates the value against the key's schema (`422 validation-failed`, `#/body/value`) and requires a strong `If-Match` checked inside the write against the stored state; a weak or stale tag is `412`, a missing one `428` (#76 finding 8). The ETag is the time of the last change. Changes are audited as `settings.changed` with the before and after values, as the settings service already does (SEC-040).
- Audit record handlers: `listAuditRecords` and `getAuditRecord` for `audit.read` (administrators), newest first by `seq`, with the `since`, `until`, `actor_id`, `action` (exact, or a prefix ending in `.`), `target_type`, `target_id`, `outcome`, `correlation_id` and `site_id` filters and keyset paging. `hash` and `prev_hash` are hex-encoded and `client_ip` is host text. There is no write path (SEC-041).
- Vertical tests through the production chain (`go test -tags integration ./internal/api/handlers/settings/... ./internal/api/handlers/audit/...`).

### Known limitations
- The audit module has no read API yet, so the read-only query lives in `internal/app/mount_audit.go`, the composition file this card owns. Moving it into `internal/audit` is a small follow-up outside this card's paths.
- No M1 setting needs step-up; per-key step-up arrives with the M2 safety-limit keys (#74 finding 6).
- The module rules entries for `internal/app/mount_settings.go` and `internal/app/mount_audit.go` were added by #144.
