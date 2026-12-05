# Plugin protocol toolchain (owned by CARD-M1-06; SPEC-003 section 3.12).
# Rules are in buf.yaml, generation is described in buf.gen.yaml.

# Pinned tool versions, built with the Go toolchain into bin/tools (the Go
# checksum database verifies the module contents). All are development tools,
# never linked into or shipped with the product: buf is Apache-2.0,
# protoc-gen-go BSD-3-Clause, protoc-gen-go-grpc Apache-2.0. protoc-gen-go has no
# version here: it comes from the google.golang.org/protobuf that go.mod
# requires, so the generator and the runtime stay in step.
BUF_VERSION                ?= v1.76.0
PROTOC_GEN_GO_GRPC_VERSION ?= v1.6.2

PROTO_TOOLS_DIR := $(BIN_DIR)/tools
# buf.gen.yaml names this directory.
PROTO_PLUGINS   := $(PROTO_TOOLS_DIR)/proto-plugins
PROTO_EXE       := $(shell $(GO) env GOEXE)
BUF             := $(PROTO_TOOLS_DIR)/buf-$(BUF_VERSION)/buf$(PROTO_EXE)
PROTO_BUILD_ENV  = GOOS= GOARCH= GOFLAGS=

PROTO_GEN_DIR := gen
PROTO_WORK    := $(BIN_DIR)/proto
# Base ref of the breaking-change check; CI passes the PR base commit.
PROTO_BASE    ?= origin/main

LINT_TARGETS      += proto-lint
TEST_UNIT_TARGETS += proto-test
GEN_TARGETS       += proto-gen
GEN_CHECK_TARGETS += proto-gen-check

.PHONY: proto-lint proto-plugins proto-gen proto-gen-check proto-build proto-breaking proto-compare proto-test

$(BUF):
	$(PROTO_BUILD_ENV) GOBIN="$(CURDIR)/$(@D)" $(GO) install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)

proto-lint: $(BUF)
	"$(BUF)" lint

# Rebuilt on every run (cheap with a warm Go cache), so a version change always
# takes effect. They are built one after the other here: buf starts its plugins
# in parallel, and two "go run" sharing one cache fail on Windows.
proto-plugins:
	$(PROTO_BUILD_ENV) $(GO) build -o "$(PROTO_PLUGINS)/protoc-gen-go$(PROTO_EXE)" google.golang.org/protobuf/cmd/protoc-gen-go
	$(PROTO_BUILD_ENV) GOBIN="$(CURDIR)/$(PROTO_PLUGINS)" $(GO) install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)

# goimports (make/go.mk) groups the imports as "make fmt-check" expects.
proto-gen: $(BUF) proto-plugins $(GOIMPORTS)
	"$(BUF)" generate
	"$(GOIMPORTS)" -w $(PROTO_GEN_DIR)/go

# Drift check: regeneration must not change, add or remove a file compared with
# the git index, and gen/ holds nothing but generated code.
proto-gen-check: proto-gen
	git diff --exit-code --stat -- $(PROTO_GEN_DIR)
	@new="$$(git ls-files --others --exclude-standard -- $(PROTO_GEN_DIR))"; \
	if [ -n "$$new" ]; then echo "generated files not committed:"; echo "$$new"; exit 1; fi
	@extra="$$(git ls-files -- $(PROTO_GEN_DIR) | grep -v -E '^$(PROTO_GEN_DIR)/(\.gitattributes$$|go/.*\.pb\.go$$)' || true)"; \
	if [ -n "$$extra" ]; then echo "files the generator does not write:"; echo "$$extra"; exit 1; fi

proto-build:
	$(GO) build ./$(PROTO_GEN_DIR)/...

# Compares proto/ in the working tree with proto/ at the merge base of
# PROTO_BASE and HEAD. Both sides use the buf.yaml of the working tree.
# PR_LABELS (comma separated) comes from the environment.
proto-breaking: $(BUF)
	@set -e; \
	rev="$$(git merge-base "$(PROTO_BASE)" HEAD)" || { echo "no merge base with $(PROTO_BASE) (fetch it first)"; exit 1; }; \
	listed="$$(git ls-tree --name-only "$$rev" -- proto)"; \
	if [ -z "$$listed" ]; then echo "breaking: proto/ does not exist at $$rev, nothing to compare"; exit 0; fi; \
	dir="$(PROTO_WORK)/breaking"; rm -rf "$$dir"; mkdir -p "$$dir/base" "$$dir/head"; \
	git archive --format=tar -o "$$dir/base.tar" "$$rev" proto; \
	tar -x -f "$$dir/base.tar" -C "$$dir/base"; \
	cp -R proto "$$dir/head/proto"; \
	cp buf.yaml "$$dir/base/"; cp buf.yaml "$$dir/head/"; \
	echo "breaking: comparing with $$rev"; \
	$(MAKE) --no-print-directory proto-compare PROTO_COMPARE_DIR="$$dir"

# The verdict on PROTO_COMPARE_DIR/{base,head}. buf exits with 100 when it
# reports findings; only that result can be accepted with the label gate:G1.
# Every other failure stands. "buf breaking" also exits with 100 for a file that
# does not compile, so both sides must build first.
proto-compare: $(BUF)
	@for side in base head; do \
		( cd "$(PROTO_COMPARE_DIR)/$$side" && "$(CURDIR)/$(BUF)" build ) || { echo "breaking: the $$side protocol does not compile"; exit 1; }; \
	done
	@rc=0; ( cd "$(PROTO_COMPARE_DIR)" && "$(CURDIR)/$(BUF)" breaking head --against base ) || rc=$$?; \
	if [ $$rc -eq 0 ]; then echo "breaking: no breaking change"; exit 0; fi; \
	if [ $$rc -ne 100 ]; then echo "breaking: buf failed with status $$rc"; exit 1; fi; \
	case ",$$PR_LABELS," in \
	*,gate:G1,*) echo "breaking: accepted, the PR is labelled gate:G1 (SPEC-003 section 3.12)";; \
	*) echo "breaking: breaking protocol change without the label gate:G1 (SPEC-003 section 3.12)"; exit 1;; \
	esac

# Proves that the gates above reject what they must, on scratch copies of proto/,
# and that the generated code imports only the standard library and the two
# modules the card allows.
proto-test: $(BUF)
	@set -e; \
	work="$(PROTO_WORK)/test"; rm -rf "$$work"; mkdir -p "$$work"; \
	fresh() { \
		dir="$$work/$$1"; mkdir -p "$$dir/base" "$$dir/head"; \
		for side in base head; do cp -R proto "$$dir/$$side/proto"; cp buf.yaml "$$dir/$$side/"; done; \
		file="$$dir/head/proto/onm/plugin/v1/$$2"; orig="$$dir/base/proto/onm/plugin/v1/$$2"; \
	}; \
	edit() { \
		sed "$$1" "$$orig" > "$$file"; \
		if cmp -s "$$orig" "$$file"; then echo "FAIL $$name: the edit changed nothing"; exit 1; fi; \
	}; \
	expect() { \
		want="$$1"; labels="$$2"; text="$$3"; rc=0; \
		out="$$(PR_LABELS="$$labels" $(MAKE) --no-print-directory proto-compare PROTO_COMPARE_DIR="$$dir" 2>&1)" || rc=$$?; \
		got=pass; [ $$rc -eq 0 ] || got=fail; \
		if [ "$$got" != "$$want" ] || ! printf '%s\n' "$$out" | grep -q -F -e "$$text"; then \
			echo "FAIL $$name [labels=$$labels]: want $$want with '$$text', got $$got:"; printf '%s\n' "$$out"; exit 1; \
		fi; \
		echo "ok   $$name [labels=$$labels]: $$got"; \
	}; \
	name=unchanged; fresh $$name common.proto; \
	expect pass "" "no breaking change"; \
	name=additive; fresh $$name common.proto; \
	printf '\nmessage ProtoSelfTest {\n  string value = 1;\n}\n' >> "$$file"; \
	expect pass "" "no breaking change"; \
	name=field-renamed; fresh $$name common.proto; \
	edit 's/uint32 minor = 2;/uint32 renamed = 2;/'; \
	expect fail "" 'changed name from "minor"'; \
	expect fail "gate:G0,gate:G10" "without the label gate:G1"; \
	expect pass "gate:G0,gate:G1" "accepted"; \
	name=rpc-removed; fresh $$name plugin.proto; \
	edit '/rpc Shutdown(/d'; \
	expect fail "" 'Previously present RPC "Shutdown"'; \
	expect pass "gate:G1" "accepted"; \
	name=invalid-proto; fresh $$name common.proto; \
	printf '\nmessage {\n' >> "$$file"; \
	expect fail "gate:G1" "the head protocol does not compile"; \
	name=lint-violation; fresh $$name common.proto; \
	printf '\nmessage ProtoSelfTest {\n  string badName = 1;\n}\n' >> "$$file"; \
	rc=0; out="$$( cd "$$dir/head" && "$(CURDIR)/$(BUF)" lint 2>&1 )" || rc=$$?; \
	if [ $$rc -eq 0 ] || ! printf '%s\n' "$$out" | grep -q -F badName; then echo "FAIL $$name: lint accepted it"; printf '%s\n' "$$out"; exit 1; fi; \
	echo "ok   $$name: rejected"; \
	imports="$$($(GO) list -f '{{range .Imports}}{{println .}}{{end}}' ./$(PROTO_GEN_DIR)/...)"; \
	other="$$(printf '%s\n' "$$imports" | grep -E '^[^/]+\.[^/]+/' | grep -v -E '^(google\.golang\.org/(grpc|protobuf)|github\.com/anhtn1980/opennetmanager/gen)(/|$$)' || true)"; \
	if [ -z "$$imports" ] || [ -n "$$other" ]; then echo "FAIL imports of $(PROTO_GEN_DIR)/: $$other"; exit 1; fi; \
	echo "ok   generated code imports only the standard library, grpc and protobuf"
