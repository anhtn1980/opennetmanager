### Added
- Module-boundary lint `tools/modlint` (CARD-M1-03; ADR-002), part of `make lint` through `make/modlint.mk`. Rules R1–R5 with their module, shared-package and database allow-lists in `tools/modlint/rules.yaml`. It reads the non-test and test files of every package of the root module, including files and directories excluded by build constraints.
- Dependency `golang.org/x/tools` v0.52.0 (BSD-3-Clause; M1_PLAN §14, tests/tools), used only by `tools/modlint`; `golang.org/x/mod` v0.42.0 (BSD-3-Clause) as an indirect requirement.

### Changed
- Two imports that broke the new rules were fixed in code, without a rule change or exemption. The owner approved this and the extension of the card's owned paths to `tools/schemasnap/`, `internal/platform/db/schematest/`, `internal/inventory/store/site_integration_test.go` and `internal/collector/store/store_integration_test.go` (option A, relayed by the coordinating session; the last file needed no change).
  - `tools/schemasnap` gets its pool from the new `schematest.Open` and no longer imports `pgxpool` (R5).
  - The inventory store integration test uses its own stand-in for the collector module's `SiteUse` (R1). The real `SiteInUse` stays tested in `internal/collector/store`.

### Open
- The real inventory/collector pairing (`inventory/store.New` with `collector/store.SiteInUse`) is untested until the composition root exists. Follow-up for CARD-M1-30.
- As CARD-M1-29, 30 and 32–40 are written, R1 would reject some of their planned imports; not decided.
