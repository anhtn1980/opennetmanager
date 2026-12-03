# Core Go targets (owned by CARD-M1-01). Appends to the aggregation variables
# defined in the top-level Makefile.

GO      ?= go
GOFMT   ?= gofmt
BIN_DIR ?= bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
VERSION_PKG := github.com/anhtn1980/opennetmanager/internal/version
LDFLAGS := -X $(VERSION_PKG).Version=$(VERSION) -X $(VERSION_PKG).Commit=$(COMMIT) -X $(VERSION_PKG).Date=$(DATE)

FMT_TARGETS           += core-fmt-check
LINT_TARGETS          += core-vet
TEST_UNIT_TARGETS     += core-test-unit
TEST_CONTRACT_TARGETS += core-test-contract
INTEGRATION_TARGETS   += core-test-integration
BUILD_TARGETS         += core-build

.PHONY: core-fmt-check core-vet core-test-unit core-test-contract core-test-integration core-build

# Checks tracked and untracked-but-not-ignored files only, so agent worktrees and
# node_modules are skipped. Files deleted but not yet staged are filtered out.
core-fmt-check:
	@list="$$(git ls-files -co --exclude-standard -- '*.go')" || exit 1; \
	files=""; for f in $$list; do if [ -f "$$f" ]; then files="$$files $$f"; fi; done; \
	if [ -z "$$files" ]; then exit 0; fi; \
	out="$$($(GOFMT) -l $$files)" || exit 1; \
	if [ -n "$$out" ]; then echo "gofmt needed for:"; echo "$$out"; exit 1; fi

core-vet:
	$(GO) vet ./...

core-test-unit:
	$(GO) test ./...

core-test-contract:
	$(GO) test -tags contract ./...

core-test-integration:
	$(GO) test -tags integration ./...

core-build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/onm-server ./cmd/onm-server
