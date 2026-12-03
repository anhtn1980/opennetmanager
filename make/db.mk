# Database targets (owned by CARD-M1-04). Both need Docker or
# ONM_TEST_DATABASE_URL.
#
# core-test-integration already runs every integration test, but without -v.
# db-test-integration is appended as well so that the database tests run again,
# uncached whoever calls it, and name every test in the log: a job log then
# shows which of them ran against PostgreSQL and that none was skipped.

INTEGRATION_TARGETS += db-test-integration

.PHONY: db-test-integration db-schema-snapshot

db-test-integration:
	$(GO) test -tags integration -count=1 -v ./internal/platform/db/... ./tools/schemasnap/

# make db-schema-snapshot TABLE=<table> [AMEND=<owner table>]
db-schema-snapshot:
	@test -n "$(TABLE)" || { echo "usage: make db-schema-snapshot TABLE=<table> [AMEND=<owner table>]"; exit 2; }
	$(GO) run ./tools/schemasnap -table "$(TABLE)" $(if $(AMEND),-amend "$(AMEND)")
