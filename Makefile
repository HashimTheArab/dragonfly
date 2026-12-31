GOLANGCI_LINT_VERSION := 2.11.4
GOLANGCI_LINT_ARGS := run ./...

.PHONY: lint lint-ci

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCI_LINT_VERSION) $(GOLANGCI_LINT_ARGS)

# The GitHub Actions lint jobs run on Linux amd64.
lint-ci:
	@set -eu; \
	dir=$$(mktemp -d); \
	trap 'rm -rf "$$dir"' EXIT; \
	archive=golangci-lint-$(GOLANGCI_LINT_VERSION)-linux-amd64; \
	curl --fail --silent --show-error --location --retry 3 \
		"https://github.com/golangci/golangci-lint/releases/download/v$(GOLANGCI_LINT_VERSION)/$$archive.tar.gz" \
		-o "$$dir/$$archive.tar.gz"; \
	printf '%s  %s\n' 200c5b7503f67b59a6743ccf32133026c174e272b930ee79aa2aa6f37aca7ef1 \
		"$$dir/$$archive.tar.gz" | sha256sum --check --quiet; \
	tar -xzf "$$dir/$$archive.tar.gz" -C "$$dir" --strip-components=1 "$$archive/golangci-lint"; \
	"$$dir/golangci-lint" $(GOLANGCI_LINT_ARGS)
