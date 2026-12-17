# Tier-S synthetic fixtures and the fixture lint (owned by CARD-M1-49;
# SPEC-003 section 3.16, SEC-085). Details: tools/devsim-gen/README.md.

SIM_GEN     = $(GO) run ./tools/devsim-gen
# Generated sets go below bin/, which git ignores.
SIM_GEN_OUT ?= bin/sim-fixtures

LINT_TARGETS        += fixture-lint
INTEGRATION_TARGETS += sim-tier-s

.PHONY: fixture-lint sim-fixtures sim-fixtures-update sim-tier-s

# Fails when a fixture or any file under testdata/ is not synthetic.
fixture-lint:
	$(GO) run ./tools/fixturelint testdata tools/devsim/testdata

# Writes the full tier-S set (300 devices) and the special fixtures, including
# fdb-oversized, to $(SIM_GEN_OUT). Serve them with
# make sim-up SIM_FIXTURES=$(SIM_GEN_OUT)/tier-s.
sim-fixtures:
	$(SIM_GEN) generate --set tier-s --out "$(SIM_GEN_OUT)/tier-s"
	$(SIM_GEN) generate --set special --out "$(SIM_GEN_OUT)/special"
	$(SIM_GEN) verify --fixtures "$(SIM_GEN_OUT)/tier-s" --devices 300 --neighbours
	$(GO) run ./tools/fixturelint "$(SIM_GEN_OUT)"

# Rewrites the curated subset committed under testdata/fixtures. A unit test
# fails when the committed files and the generator disagree.
sim-fixtures-update:
	$(SIM_GEN) generate --set curated --out testdata/fixtures

# Generates the full set, starts the simulator with it (Docker), checks that all
# 300 devices answer with their own sysName and reports the time and the peak
# memory. It uses the same fixed subnets as sim-smoke, so the two must not run
# in parallel.
sim-tier-s:
	$(SIM_GEN) tier-s --name "$(SIM_NAME)-tier-s"
