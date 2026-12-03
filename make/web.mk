# Web UI targets (owned by CARD-M1-08). Needs Node (see web/package.json).

NODE ?= node
NPM  ?= npm

WEB_DIR   := web
WEB_MODS  := $(WEB_DIR)/node_modules
WEB_STAMP := $(WEB_MODS)/.package-lock.json

LINT_TARGETS      += web-typecheck web-lint
TEST_UNIT_TARGETS += web-test

.PHONY: web-install web-shield web-typecheck web-lint web-test web-build

# Install scripts are never run (SEC-080); the one step this project needs is
# done by web-shield.
$(WEB_STAMP): $(WEB_DIR)/package.json $(WEB_DIR)/package-lock.json
	cd $(WEB_DIR) && $(NPM) ci --ignore-scripts --no-audit --no-fund
	$(NODE) $(WEB_DIR)/scripts/shield-node-modules.mjs
	touch $@

# Hides web/node_modules from the Go toolchain, also after a manual npm install.
web-shield: $(WEB_STAMP)
	$(NODE) $(WEB_DIR)/scripts/shield-node-modules.mjs

web-install: web-shield

web-typecheck: web-shield
	cd $(WEB_DIR) && $(NPM) run typecheck

web-lint: web-shield
	cd $(WEB_DIR) && $(NPM) run lint

web-test: web-shield
	cd $(WEB_DIR) && $(NPM) test

# Builds web/dist and checks it for foreign origins, inline scripts and eval.
# The server embeds web/dist, so run this before building a release binary.
web-build: web-shield
	cd $(WEB_DIR) && $(NPM) run build
