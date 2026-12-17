# Docker Compose reference deployment (owned by CARD-M1-46; ADR-009, SPEC-004
# SEC-013, SEC-073, SEC-075). Details: deploy/compose/README.md. Needs Docker
# with Compose; not part of "make build" or "make check".
#
#   make image compose-secrets compose-up compose-check compose-down

COMPOSE_DIR  := deploy/compose
COMPOSE      ?= $(DOCKER) compose -f $(COMPOSE_DIR)/compose.yaml
# The secrets must belong to the container users, so the bootstrap runs as root.
COMPOSE_SUDO ?= $(if $(filter 0,$(shell id -u)),,sudo)

.PHONY: compose-secrets compose-up compose-check compose-logs compose-down

# Generates deploy/compose/secrets/ once; refuses to overwrite.
compose-secrets:
	$(COMPOSE_SUDO) sh $(COMPOSE_DIR)/bootstrap-secrets.sh

# Starts the stack with the image built by "make image" (onm-server:dev).
compose-up:
	$(COMPOSE) up -d --no-build

# Security settings, ports, /health and /ready, first-start log lines.
compose-check:
	COMPOSE="$(COMPOSE)" sh $(COMPOSE_DIR)/check.sh

compose-logs:
	$(COMPOSE) logs --no-color

# Removes the containers and both volumes (database and TLS material). The
# secrets stay in deploy/compose/secrets/.
compose-down:
	$(COMPOSE) down --volumes --remove-orphans
