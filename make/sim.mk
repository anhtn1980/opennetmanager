# SNMP device simulator (owned by CARD-M1-11; SPEC-003 section 3.16). Details:
# tools/devsim/README.md. All targets but sim-validate need Docker.

# Prefix of the container and network names. The networks use fixed
# documentation subnets, so one simulator at a time fits on a Docker host.
SIM_NAME     ?= onm-devsim
SIM_FIXTURES ?= tools/devsim/testdata
SIM           = $(GO) run ./tools/devsim

INTEGRATION_TARGETS += sim-smoke

.PHONY: sim-validate sim-up sim-down sim-smoke

sim-validate:
	$(SIM) validate --fixtures "$(SIM_FIXTURES)"

sim-up:
	$(SIM) up --name "$(SIM_NAME)" --fixtures "$(SIM_FIXTURES)"

sim-down:
	$(SIM) down --name "$(SIM_NAME)"

# Starts a simulator of its own, checks the baseline fixtures with net-snmp over
# v1, v2c and v3 authPriv from a client container, and removes it.
sim-smoke:
	$(SIM) smoke --name "$(SIM_NAME)-smoke"
