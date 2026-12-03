# API contract toolchain (owned by CARD-M1-05). Details: tools/apigen/README.md.

NODE ?= node
NPM  ?= npm

APIGEN_DIR   := tools/apigen
APIGEN_MODS  := $(APIGEN_DIR)/node_modules
APIGEN_STAMP := $(APIGEN_MODS)/.package-lock.json
# Entry points are run with node: make on Windows cannot start the .bin shims.
SPECTRAL     := $(NODE) $(APIGEN_MODS)/@stoplight/spectral-cli/dist/index.js
OPENAPI_TS   := $(NODE) $(APIGEN_MODS)/openapi-typescript/bin/cli.js
TSC          := $(NODE) $(APIGEN_MODS)/typescript/bin/tsc
API_SPEC     := api/openapi.yaml
API_TS       := web/src/api/gen/schema.d.ts
API_GEN_DIRS := internal/api/gen web/src/api/gen
# Base ref of the breaking-change check; CI passes the PR base commit.
API_BASE     ?= origin/main

LINT_TARGETS      += api-lint
TEST_UNIT_TARGETS += api-test
GEN_TARGETS       += api-gen
GEN_CHECK_TARGETS += api-gen-check

.PHONY: api-lint api-test api-gen api-gen-go api-gen-ts api-gen-check api-ts-check api-breaking api-mock api-mock-smoke

# Install scripts are not needed by these tools and are never run (SEC-080).
$(APIGEN_STAMP): $(APIGEN_DIR)/package.json $(APIGEN_DIR)/package-lock.json
	cd $(APIGEN_DIR) && $(NPM) ci --ignore-scripts --no-audit --no-fund
	touch $@

api-lint: $(APIGEN_STAMP)
	$(NODE) $(APIGEN_DIR)/redocly-lint.mjs
	$(SPECTRAL) lint $(API_SPEC) --ruleset api/.spectral.yaml --fail-severity=warn
	cd $(APIGEN_DIR) && $(GO) run . permissions

# tools/apigen is its own Go module, so the root "go test ./..." skips it.
api-test:
	cd $(APIGEN_DIR) && $(GO) vet ./... && $(GO) test ./...

api-gen: api-gen-go api-gen-ts

api-gen-go:
	cd $(APIGEN_DIR) && $(GO) run . gen

api-gen-ts: $(APIGEN_STAMP)
	$(OPENAPI_TS) $(API_SPEC) -o $(API_TS)

api-ts-check: $(APIGEN_STAMP)
	$(TSC) --noEmit --strict $(API_TS)

# Drift check: regeneration must not change, add or remove a file compared with
# the git index.
api-gen-check: api-gen
	git diff --exit-code --stat -- $(API_GEN_DIRS)
	@new="$$(git ls-files --others --exclude-standard -- $(API_GEN_DIRS))"; \
	if [ -n "$$new" ]; then echo "generated files not committed:"; echo "$$new"; exit 1; fi
	@# internal/api/gen is recreated on every run; web/src/api/gen is not.
	@extra="$$(git ls-files -- web/src/api/gen | grep -v -x -F -e $(API_TS) -e web/src/api/gen/.gitattributes || true)"; \
	if [ -n "$$extra" ]; then echo "files the generator does not write:"; echo "$$extra"; exit 1; fi
	$(MAKE) --no-print-directory api-ts-check

# PR_LABELS (comma separated) comes from the environment.
api-breaking:
	cd $(APIGEN_DIR) && $(GO) run . breaking -base "$(API_BASE)"

api-mock: $(APIGEN_STAMP)
	$(NODE) $(APIGEN_DIR)/mock.mjs

api-mock-smoke: $(APIGEN_STAMP)
	$(NODE) $(APIGEN_DIR)/mock.mjs --smoke
