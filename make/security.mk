# Supply-chain gates (owned by CARD-M1-07; SPEC-004 SEC-080, SEC-082, SEC-085).
# Run from CI by ci-security.yml. Only the offline workflow check joins
# "make lint"; the scans need network access and run as "make security".

# Pinned tool versions, built with `go install` into bin/tools (the Go checksum
# database verifies the module contents). All are tools_only in the licence
# policy. Keep gitleaks in step with .pre-commit-config.yaml.
GOVULNCHECK_VERSION ?= v1.10.0
OSV_SCANNER_VERSION ?= v2.7.1
GO_LICENSES_VERSION ?= v2.0.1
GITLEAKS_VERSION    ?= v8.30.1

SEC_TOOLS_DIR := $(BIN_DIR)/tools
SEC_EXE       := $(shell $(GO) env GOEXE)
GOVULNCHECK   := $(SEC_TOOLS_DIR)/govulncheck-$(GOVULNCHECK_VERSION)/govulncheck$(SEC_EXE)
OSV_SCANNER   := $(SEC_TOOLS_DIR)/osv-scanner-$(OSV_SCANNER_VERSION)/osv-scanner$(SEC_EXE)
GO_LICENSES   := $(SEC_TOOLS_DIR)/go-licenses-$(GO_LICENSES_VERSION)/go-licenses$(SEC_EXE)
GITLEAKS      := $(SEC_TOOLS_DIR)/gitleaks-$(GITLEAKS_VERSION)/gitleaks$(SEC_EXE)

# Reports and throw-away npm installs. The "_" keeps `go ./...` out of the
# installed packages.
SEC_OUT   := $(BIN_DIR)/security
SEC_NPM   := $(SEC_OUT)/_npm
SEC_BUILD  = GOOS= GOARCH= GOFLAGS= GOBIN="$(CURDIR)/$(@D)" $(GO) install
NPM_CI    := $(NPM) ci --ignore-scripts --no-audit --no-fund
# The product ships for Linux, so scan that build, test and tagged code included.
SEC_GOENV := GOOS=linux GOARCH=amd64 CGO_ENABLED=0

LINT_TARGETS += security-actions

.PHONY: security security-actions security-lockfiles security-policy security-vuln security-licenses security-secrets

security: security-policy security-licenses security-vuln security-secrets

$(GOVULNCHECK):
	$(SEC_BUILD) golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

$(OSV_SCANNER):
	$(SEC_BUILD) github.com/google/osv-scanner/v2/cmd/osv-scanner@$(OSV_SCANNER_VERSION)

$(GO_LICENSES):
	$(SEC_BUILD) github.com/google/go-licenses/v2@$(GO_LICENSES_VERSION)

$(GITLEAKS):
	$(SEC_BUILD) github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)

security-actions:
	$(GO) run ./tools/ci/check-actions-pinned

security-lockfiles:
	$(GO) run ./tools/ci/check-lockfiles

security-policy: security-actions security-lockfiles

# govulncheck covers every Go module; osv-scanner every go.mod and npm lockfile.
# osv-scanner reads go.mod (the module graph), not go.sum. Its exit status 1 only
# means "findings"; tools/ci/vulngate gives the verdict.
security-vuln: $(GOVULNCHECK) $(OSV_SCANNER)
	@rm -rf "$(SEC_OUT)/vuln" && mkdir -p "$(SEC_OUT)/vuln"
	@set -e; reports=""; n=0; \
	for mod in $$(git ls-files -- 'go.mod' '*/go.mod'); do \
		n=$$((n+1)); out="$(CURDIR)/$(SEC_OUT)/vuln/govulncheck-$$n.json"; \
		echo "== govulncheck $$mod"; \
		( cd "$$(dirname "$$mod")" && $(SEC_GOENV) "$(CURDIR)/$(GOVULNCHECK)" -format json -test -tags integration,contract ./... > "$$out" ); \
		reports="$$reports -govulncheck $$out"; \
	done; \
	args=""; for f in $$(git ls-files -- 'go.mod' '*/go.mod' 'package-lock.json' '*/package-lock.json'); do args="$$args -L $$f"; done; \
	echo "== osv-scanner$$args"; \
	rc=0; "$(OSV_SCANNER)" scan source --config tools/ci/osv-scanner.toml --format json $$args > "$(SEC_OUT)/vuln/osv.json" || rc=$$?; \
	if [ $$rc -gt 1 ]; then echo "osv-scanner failed with status $$rc"; exit 1; fi; \
	$(GO) run ./tools/ci/vulngate $$reports -osv "$(SEC_OUT)/vuln/osv.json"

# Go: every package of the root module including tests. Web: every package of
# web/package-lock.json, installed without running its scripts into a scratch
# directory so a developer's web/node_modules is left alone.
security-licenses: $(GO_LICENSES)
	@rm -rf "$(SEC_OUT)/licenses" "$(SEC_NPM)" && mkdir -p "$(SEC_OUT)/licenses" "$(SEC_NPM)/checker"
	$(SEC_GOENV) GOFLAGS=-tags=integration,contract "$(GO_LICENSES)" report ./... --include_tests > "$(SEC_OUT)/licenses/go.csv"
	@set -e; npmargs=""; \
	if git ls-files --error-unmatch web/package.json >/dev/null 2>&1; then \
		cp tools/licenses/package.json tools/licenses/package-lock.json "$(SEC_NPM)/checker/"; \
		( cd "$(SEC_NPM)/checker" && $(NPM_CI) ); \
		mkdir -p "$(SEC_NPM)/web" && cp web/package.json web/package-lock.json "$(SEC_NPM)/web/"; \
		( cd "$(SEC_NPM)/web" && $(NPM_CI) ); \
		$(NODE) "$(SEC_NPM)/checker/node_modules/license-checker/bin/license-checker" --start "$(SEC_NPM)/web" --json > "$(SEC_OUT)/licenses/web.json"; \
		npmargs="-npm-lock web/package-lock.json -npm $(SEC_OUT)/licenses/web.json"; \
	else \
		echo "web/package.json is not in the repository: no web dependencies to scan"; \
	fi; \
	$(GO) run ./tools/licenses/check -go "$(SEC_OUT)/licenses/go.csv" $$npmargs

# Scans the history reachable from HEAD (not other branches), then the files of
# HEAD, which also covers content introduced by a merge commit. Exceptions go
# into .gitleaks.toml only: inline "gitleaks:allow" comments are ignored.
SEC_GITLEAKS_FLAGS := --config .gitleaks.toml --redact --no-banner --verbose --ignore-gitleaks-allow

security-secrets: $(GITLEAKS)
	@test "$$(git rev-parse --is-shallow-repository)" = false || { echo "secret scan needs the full history (shallow clone)"; exit 1; }
	"$(GITLEAKS)" git $(SEC_GITLEAKS_FLAGS) --log-opts="--full-history HEAD" .
	@rm -rf "$(SEC_OUT)/tree" && mkdir -p "$(SEC_OUT)/tree"
	git archive HEAD | tar -x -C "$(SEC_OUT)/tree"
	"$(GITLEAKS)" dir $(SEC_GITLEAKS_FLAGS) "$(SEC_OUT)/tree"
