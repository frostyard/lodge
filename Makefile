# Lodge's gates (core ADR-0044):
#   make verify   credential-free, changes no file: what a reviewer runs
#   make check    make fmt, then make verify
#   make ci       what CI runs: verify, the corrections check against BASE,
#                 the race detector and the linux amd64 and arm64 builds of
#                 the command and the window
#   make bump     the maintainer's release command: it tags main and pushes
#                 the tag (core ADR-0012, ADR-0018). Agents never run it.
#
# Every target is a command, not a file: declare each one .PHONY.
.PHONY: all build clean fmt lint lint-version-check test tidy verify-template verify check ci corrections-base help
.PHONY: svu-version-check bump-main-check tag-check bump-version bump

NODE_MAJOR := $(shell node -p "process.versions.node.split('.')[0]" 2>/dev/null)

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_TIME := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
MAIN_VARS := -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(BUILD_TIME) -X main.builtBy=make
LDFLAGS := -ldflags "$(MAIN_VARS)"
# The window is MyGo's production build (ADR-0020): no inspector and no
# automation plugin. MyGo loads GTK 4 at run time, so it needs no CGO either.
WINDOW_TAGS := mygo_noinspector
WINDOW_LDFLAGS := -ldflags "$(MAIN_VARS) -X github.com/egoist/mygo.production=1"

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

# The svu release, read from mise.toml (core ADR-0043). make bump derives the
# next version with it. `svu --version` prints "GitVersion:    MAJOR.MINOR.PATCH".
SVU_VERSION := $(strip $(shell sed -n 's/^svu = "\(.*\)"/\1/p' mise.toml 2>/dev/null))
SVU ?= svu
# The first release. Go's module index holds v0.1.0 to v0.7.2 of the archived
# repository under this module path, so no tag may be lower (ADR-0006).
FIRST_VERSION := v0.8.0

all: fmt build

## build: Build build/lodge and build/lodge-window
build:
	CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o build/lodge ./cmd/lodge-cli
	CGO_ENABLED=0 $(GO) build -tags $(WINDOW_TAGS) $(WINDOW_LDFLAGS) -o build/lodge-window ./cmd/lodge-window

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
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -tags $(WINDOW_TAGS) $(WINDOW_LDFLAGS) -o build/ci-linux-amd64/lodge-window ./cmd/lodge-window
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -tags $(WINDOW_TAGS) $(WINDOW_LDFLAGS) -o build/ci-linux-arm64/lodge-window ./cmd/lodge-window
	@echo "==> ci: gate passed"

## svu-version-check: Fail unless the installed svu is the mise.toml pin
svu-version-check:
	@test -n "$(SVU_VERSION)" || { echo "mise.toml pins no svu: add the pin with mise lock before a release (core ADR-0043)"; exit 1; }
	@if ! command -v "$(SVU)" >/dev/null 2>&1; then \
		echo "svu $(SVU_VERSION) is required for make bump (not installed; run: mise install)"; \
		exit 1; \
	fi; \
	installed="$$($(SVU) --version 2>&1 | sed -n 's/^GitVersion:[[:space:]]*//p' | head -1)"; \
	if [ -z "$$installed" ]; then installed=unknown; fi; \
	if [ "$$installed" != "$(SVU_VERSION)" ]; then \
		echo "expected svu $(SVU_VERSION), found $$installed (run: mise install)"; \
		exit 1; \
	fi

## bump-main-check: Fail unless HEAD is the main branch and equals origin/main
bump-main-check:
	@branch="$$(git symbolic-ref --quiet --short HEAD)" || branch="detached HEAD"; \
	if [ "$$branch" != "main" ]; then \
		echo "make bump must run on main (core ADR-0012); found $$branch: check out main and update it first"; \
		exit 1; \
	fi; \
	if ! git fetch --quiet origin +refs/heads/main:refs/remotes/origin/main; then \
		echo "make bump cannot fetch origin main; check the remote and your network access, then retry"; \
		exit 1; \
	fi; \
	head="$$(git rev-parse HEAD)" && remote="$$(git rev-parse refs/remotes/origin/main)" || exit 1; \
	if [ "$$head" != "$$remote" ]; then \
		echo "HEAD ($$(git rev-parse --short HEAD)) is not origin/main ($$(git rev-parse --short refs/remotes/origin/main)); pull or push first so the tag lands on the released commit"; \
		exit 1; \
	fi

## tag-check: Fail unless TAG is vMAJOR.MINOR.PATCH and not below the first version (TAG=v0.8.0 make tag-check)
# The recipe reads TAG from the environment, never from make's own text, so
# a tag's name cannot become part of the command. Give a name that is not
# your own in the environment, as release.yml does: make expands an argument
# (make tag-check TAG=...) before the recipe runs, $(shell ...) included.
tag-check:
	@if ! printf '%s\n' "$$TAG" | grep -Eqx 'v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)'; then \
		echo "a release tag is vMAJOR.MINOR.PATCH; found '$$TAG'"; \
		exit 1; \
	fi; \
	lowest="$$(printf '%s\n%s\n' "$(FIRST_VERSION)" "$$TAG" | sort -V | head -1)"; \
	if [ "$$lowest" != "$(FIRST_VERSION)" ]; then \
		echo "$$TAG is below $(FIRST_VERSION), the first version: Go's module index holds v0.1.0 to v0.7.2 of the archived repository under this module path (ADR-0006)"; \
		exit 1; \
	fi

## bump-version: Print the version that make bump would tag, and change nothing
# Without a release tag the version is the first version, whatever svu
# derives from the commits (ADR-0018).
bump-version:
	@if [ -z "$$(git tag --list 'v[0-9]*.[0-9]*.[0-9]*')" ]; then \
		version="$(FIRST_VERSION)"; \
	else \
		version="$$($(SVU) next)" || { echo "svu next failed" >&2; exit 1; }; \
	fi; \
	TAG="$$version" $(MAKE) --no-print-directory tag-check >&2 || exit 1; \
	printf '%s\n' "$$version"

## bump: Tag the next version on main and push the tag (the maintainer runs it; agents never do)
bump:
	@$(MAKE) --no-print-directory svu-version-check
	@$(MAKE) --no-print-directory bump-main-check
	@$(MAKE) --no-print-directory verify
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "the working tree is not clean: commit or stash before make bump"; \
		exit 1; \
	fi
	@$(MAKE) --no-print-directory bump-main-check
	@version="$$($(MAKE) --no-print-directory bump-version)" || exit 1; \
	git tag -a "$$version" -m "Version $$version" || exit 1; \
	echo "Tagged $$version; pushing the tag to origin"; \
	git push origin "refs/tags/$$version"

## help: List the targets
help:
	@sed -n 's/^## //p' $(MAKEFILE_LIST) | column -t -s ':'

# Hooks of installed add-ons (see addons/).
-include changelog.mk
