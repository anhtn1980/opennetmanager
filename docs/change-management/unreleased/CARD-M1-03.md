### Added
- Module-boundary lint `tools/modlint` (CARD-M1-03; ADR-002), part of `make lint` through `make/modlint.mk`. Rules R1–R5 with their module, shared-package and database allow-lists in `tools/modlint/rules.yaml`. It reads the non-test and test files of every package of the root module, including files excluded by build constraints.
- Dependency `golang.org/x/tools` v0.52.0 (BSD-3-Clause; M1_PLAN §14, tests/tools), used only by `tools/modlint`; `golang.org/x/mod` v0.42.0 (BSD-3-Clause) as an indirect requirement.

### Open
- Two imports that were on `main` before this card break the rules, so `make lint` fails until a decision is made: `internal/inventory/store/site_integration_test.go` imports `internal/collector/store` (R1), and `tools/schemasnap/main.go` imports `pgxpool` (R5).
