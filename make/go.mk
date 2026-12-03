# Go quality gates for CI (owned by CARD-M1-02). Appends to the aggregation
# variables defined in the top-level Makefile; see docs/development/CI.md.

# Pinned tool versions. Tools are built with `go install` into bin/tools (git
# ignored); the Go checksum database verifies the module contents. golangci-lint
# is GPL-3.0 and used as a CI/dev binary only, never linked (ADR-017).
GOLANGCI_LINT_VERSION ?= v2.15.0
GOIMPORTS_VERSION     ?= v0.53.0

GO_TOOLS_DIR      := $(BIN_DIR)/tools
GO_EXE            := $(shell $(GO) env GOEXE)
GOLANGCI_LINT     := $(GO_TOOLS_DIR)/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint$(GO_EXE)
GOIMPORTS         := $(GO_TOOLS_DIR)/goimports-$(GOIMPORTS_VERSION)/goimports$(GO_EXE)
GO_CROSS_PLATFORMS ?= linux/amd64 linux/arm64

FMT_TARGETS  += go-gofmt-check go-goimports-check
LINT_TARGETS += go-lint

.PHONY: go-gofmt-check go-goimports-check go-lint go-tidy-check go-test-race go-test-integration go-cross go-docker-check

$(GOLANGCI_LINT):
	GOOS= GOARCH= GOFLAGS= GOBIN="$(CURDIR)/$(@D)" $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

$(GOIMPORTS):
	GOOS= GOARCH= GOFLAGS= GOBIN="$(CURDIR)/$(@D)" $(GO) install golang.org/x/tools/cmd/goimports@$(GOIMPORTS_VERSION)

# $(call go_format_check,<command printing unformatted files>,<label>)
# Same file selection as core-fmt-check: tracked and untracked-but-not-ignored.
define go_format_check
	@list="$$(git ls-files -co --exclude-standard -- '*.go')" || exit 1; \
	files=""; for f in $$list; do if [ -f "$$f" ]; then files="$$files $$f"; fi; done; \
	if [ -z "$$files" ]; then exit 0; fi; \
	out="$$($(1) $$files)" || exit 1; \
	if [ -n "$$out" ]; then echo "$(2) needed for:"; echo "$$out"; exit 1; fi
endef

go-gofmt-check:
	$(call go_format_check,$(GOFMT) -s -l,gofmt -s)

go-goimports-check: $(GOIMPORTS)
	$(call go_format_check,"$(GOIMPORTS)" -l,goimports)

go-lint: $(GOLANGCI_LINT)
	"$(GOLANGCI_LINT)" run ./...

# Fails when go.mod/go.sum differ from what `go mod tidy` would write.
go-tidy-check:
	$(GO) mod tidy -diff

# The unit suite with the race detector (needs cgo and a C compiler).
go-test-race:
	$(MAKE) test-unit GOFLAGS=-race CGO_ENABLED=1

# The integration suite without cached results: with a restored GOCACHE, go test
# could otherwise report "ok (cached)" without starting any service.
go-test-integration:
	$(MAKE) test-integration GOFLAGS=-count=1

go-cross:
	@for p in $(GO_CROSS_PLATFORMS); do \
		echo "== build $$p"; \
		CGO_ENABLED=0 GOOS="$${p%/*}" GOARCH="$${p#*/}" $(GO) build ./... || exit 1; \
	done

# Fails early, with a clear message, when integration tests have no Docker daemon.
go-docker-check:
	docker version
