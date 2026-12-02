# Core Go targets (owned by CARD-M1-01). Appends to the aggregation variables
# defined in the top-level Makefile.

GO      ?= go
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

core-fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed for:"; echo "$$out"; exit 1; fi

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
