### Added
- Migration `0002`: tables `site`, `location` and `collector`, seeded with site #1 (`default`) and the built-in collector #1 (status `offline` until something reports it online).
- `internal/inventory` with `internal/inventory/store`: list, get, create, update and soft delete of sites and locations, with same-site parents, cycle rejection, computed location paths of at most 600 characters, keyset pages and write preconditions for `If-Match` (row version from `updated_at`).
- `internal/collector` with `internal/collector/store`: read access to collectors and the check that keeps a site with collectors from being deleted.
