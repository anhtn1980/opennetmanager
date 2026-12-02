# OpenNetManager — aggregation Makefile (owned by CARD-M1-01).
#
# This file only aggregates. Every other card adds ONE fragment make/<concern>.mk
# that appends to the variables below; fragments never define the aggregate
# targets themselves. See docs/development/REPO_LAYOUT.md.

SHELL := /bin/sh
.DEFAULT_GOAL := help

# Aggregation variables. Fragments append with +=; each entry is a target name.
LINT_TARGETS          :=
FMT_TARGETS           :=
TEST_UNIT_TARGETS     :=
TEST_CONTRACT_TARGETS :=
INTEGRATION_TARGETS   :=
GEN_TARGETS           :=
GEN_CHECK_TARGETS     :=
BUILD_TARGETS         :=

# Fragments must be included before the aggregate rules (prerequisites expand
# at parse time).
-include make/*.mk

.PHONY: help fmt-check lint test-unit test-contract test-integration gen gen-check build check

help:
	@echo "Aggregate targets: fmt-check lint test-unit test-contract test-integration gen gen-check build check"

fmt-check: $(FMT_TARGETS)
lint: $(LINT_TARGETS)
test-unit: $(TEST_UNIT_TARGETS)
test-contract: $(TEST_CONTRACT_TARGETS)
test-integration: $(INTEGRATION_TARGETS)
gen: $(GEN_TARGETS)
gen-check: $(GEN_CHECK_TARGETS)
build: $(BUILD_TARGETS)

check: fmt-check lint test-unit gen-check
