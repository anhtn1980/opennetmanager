# Module-boundary lint (owned by CARD-M1-03; ADR-002). Part of "make lint".
# The rules are in tools/modlint/rules.yaml.

LINT_TARGETS += modlint

.PHONY: modlint

modlint:
	$(GO) run ./tools/modlint ./...
