# Lodge's gates (core ADR-0044):
#   make verify   credential-free, changes no file: what a reviewer runs
#   make check    make fmt, then make verify
#   make ci       what CI runs: verify, the corrections check against BASE,
#                 the race detector and the linux amd64 and arm64 builds
#
# Every target is a command, not a file: declare each one .PHONY.
.PHONY: all build clean fmt lint lint-version-check test tidy verify-template verify check ci corrections-base help

NODE_MAJOR := $(shell node -p "process.versions.node.split('.')[0]" 2>/dev/null)

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_TIME := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS := -ldflags "-X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(BUILD_TIME) -X main.builtBy=make"

GO := go
GOFMT := gofmt
# Tracked Go files, and new ones that .gitignore does not exclude.
GOFILES := $(shell git ls-files -co --exclude-standard '*.go' 2>/dev/null)

# The golangci-lint release, read from mise.toml (core ADR-0043). Change it
# there with `mise lock`, never here.
GOLANGCI_LINT_VERSION := $(strip $(shell sed -n 's/^golangci-lint = "\(.*\)"/\1/p' mise.toml 2>/dev/null))
# The Go release, from go.mod's `go` line: the only Go pin (core ADR-0043).
# golangci-lint must be built with a Go of at least this minor.
GO_VERSION := $(strip $(shell sed -n 's/^go \([0-9][0-9.]*\)[[:space:]]*$$/\1/p' go.mod 2>/dev/null))
GO_LANGUAGE := $(strip $(shell printf '%s\n' "$(GO_VERSION)" | grep -Ex '[0-9]+\.[0-9]+(\.[0-9]+)?' | cut -d. -f1,2))

all: fmt build

## build: Build build/lodge
build:
	CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o build/lodge ./cmd/lodge-cli

## clean: Remove build output
clean:
	rm -rf build/

## fmt: Format the Go files
fmt:
	@if [ -n "$(GOFILES)" ]; then $(GOFMT) -s -w $(GOFILES); fi

## lint: Run the pinned golangci-lint
lint: lint-version-check
	golangci-lint run

## lint-version-check: Fail unless golangci-lint is the mise.toml pin, built with a Go no older than go.mod's
lint-version-check:
	@test -n "$(GOLANGCI_LINT_VERSION)" || { echo "mise.toml pins no golangci-lint"; exit 1; }
	@test -n "$(GO_LANGUAGE)" || { echo "go.mod has no readable go line (go 1.MINOR.PATCH, the only Go pin; core ADR-0043)"; exit 1; }
	@installed="$$(golangci-lint version --short 2>/dev/null)" || { \
		echo "golangci-lint $(GOLANGCI_LINT_VERSION) is required (not installed; run: mise install)"; exit 1; }; \
	if [ "$$installed" != "$(GOLANGCI_LINT_VERSION)" ]; then \
		echo "expected golangci-lint $(GOLANGCI_LINT_VERSION), found $$installed (run: mise install)"; \
		exit 1; \
	fi; \
	built="$$(golangci-lint version 2>/dev/null | sed -n 's/.*built with go\([0-9.]*\).*/\1/p')"; \
	builtlang="$$(printf '%s\n' "$$built" | cut -d. -f1,2)"; \
	if [ -n "$$built" ] && [ "$$(printf '%s\n%s\n' "$(GO_LANGUAGE)" "$$builtlang" | sort -V | head -1)" != "$(GO_LANGUAGE)" ]; then \
		echo "golangci-lint $(GOLANGCI_LINT_VERSION) was built with go$$built, older than go.mod's go$(GO_LANGUAGE): bump golangci-lint first (core ADR-0043)"; \
		exit 1; \
	fi

## test: Run every Go test, the end-to-end tests included
test:
	$(GO) test ./...

## tidy: Tidy go.mod and go.sum
tidy:
	$(GO) mod tidy

## verify-template: The repository gate from the template (docs index, risk paths, action pins, README, corrections)
verify-template:
	@if ! command -v node >/dev/null 2>&1; then echo "FAIL: make verify requires Node.js 22 or later and make; run: mise install"; exit 1; fi
	@if [ "$(NODE_MAJOR)" = "" ] || [ "$(NODE_MAJOR)" -lt 22 ]; then echo "FAIL: make verify requires Node.js 22 or later and make (found: $$(node --version 2>/dev/null || echo missing)); run: mise install"; exit 1; fi
	node scripts/check-template.mjs
	node --test test/*.test.mjs

## verify: The credential-free gate that changes no file
verify: verify-template lint-version-check
	@echo "==> verify: go.mod is tidy"
	$(GO) mod tidy -diff
	@echo "==> verify: go vet"
	$(GO) vet ./...
	@echo "==> verify: gofmt"
	@unformatted="$$(if [ -n "$(GOFILES)" ]; then $(GOFMT) -s -l $(GOFILES); fi)"; \
	if [ -n "$$unformatted" ]; then echo "not formatted (run: make fmt):"; echo "$$unformatted"; exit 1; fi
	@echo "==> verify: golangci-lint $(GOLANGCI_LINT_VERSION)"
	golangci-lint run
	@echo "==> verify: tests"
	$(GO) test ./...

## check: Format, then verify
check: fmt verify

# With BASE set, compare the records in .memory/corrections/ with BASE: none
# removed or renamed, and only an empty promoted_to filled in.
corrections-base:
	@if [ -n "$(BASE)" ]; then node scripts/check-corrections.mjs --base "$(BASE)"; fi

## ci: What CI runs (make ci BASE=<ref> adds the corrections comparison)
ci: verify corrections-base
	@echo "==> ci: race detector"
	$(GO) test -race ./...
	@echo "==> ci: linux amd64 and arm64 builds"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(LDFLAGS) -o build/ci-linux-amd64/lodge ./cmd/lodge-cli
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build $(LDFLAGS) -o build/ci-linux-arm64/lodge ./cmd/lodge-cli
	@echo "==> ci: gate passed"

## help: List the targets
help:
	@sed -n 's/^## //p' $(MAKEFILE_LIST) | column -t -s ':'

# Hooks of installed add-ons (see addons/).
-include changelog.mk
