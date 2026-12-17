# End-to-end test of the M1 exit demo (owned by CARD-M1-48; SPEC-004 SEC-004,
# SEC-005, SEC-064). Playwright drives Chromium against a Compose stack of the
# image from "make image", with the stack's outbound traffic blocked. Needs
# Docker with Compose, Node, iptables and sudo; not part of "make check".
#
#   make image e2e          # install, start the stack, test, remove the stack
#
# Install scripts are never run (SEC-080); Chromium comes from "playwright
# install", which also installs the system libraries it needs (apt, sudo).

E2E_DIR       := test/e2e
E2E_STACK_DIR ?= $(CURDIR)/$(BIN_DIR)/e2e-stack
E2E_ENV       := E2E_STACK_DIR="$(E2E_STACK_DIR)"

.PHONY: e2e e2e-install e2e-up e2e-test e2e-logs e2e-down

e2e-install:
	cd $(E2E_DIR) && $(NPM) ci --ignore-scripts --no-audit --no-fund
	cd $(E2E_DIR) && npx --no-install playwright install --with-deps chromium

e2e-up:
	$(E2E_ENV) sh $(E2E_DIR)/stack.sh up

e2e-test:
	cd $(E2E_DIR) && $(E2E_ENV) npx --no-install playwright test

# The server log, for the CI job's record; the setup token in it is spent.
e2e-logs:
	$(E2E_ENV) sh $(E2E_DIR)/stack.sh logs

e2e-down:
	$(E2E_ENV) sh $(E2E_DIR)/stack.sh down

# Removes the stack whether start-up or the test failed, and keeps the first
# failure's status: a failed start may already have left firewall rules or
# containers behind.
e2e: e2e-install
	status=0; $(MAKE) e2e-up || status=$$?; \
	if [ "$$status" = 0 ]; then $(MAKE) e2e-test || status=$$?; fi; \
	$(MAKE) e2e-down; exit $$status
