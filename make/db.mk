# Database targets (owned by CARD-M1-04).
#
# The database integration tests already run as part of `make test-integration`
# (core-test-integration runs `go test -tags integration ./...`), so nothing is
# appended to INTEGRATION_TARGETS: that would run them twice. The targets here
# are for focused work. Both need Docker or ONM_TEST_DATABASE_URL.

.PHONY: db-test-integration db-schema-snapshot

db-test-integration:
	$(GO) test -tags integration -count=1 ./internal/platform/db/...

# make db-schema-snapshot TABLE=<table> [AMEND=<owner table>]
db-schema-snapshot:
	@test -n "$(TABLE)" || { echo "usage: make db-schema-snapshot TABLE=<table> [AMEND=<owner table>]"; exit 2; }
	$(GO) run ./tools/schemasnap -table "$(TABLE)" $(if $(AMEND),-amend "$(AMEND)")
