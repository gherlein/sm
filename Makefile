# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOVET=$(GOCMD) vet
GOGET=$(GOCMD) get
GOMOD=$(GOCMD) mod

VULN_INSTALL=install golang.org/x/vuln/cmd/govulncheck@latest

BINDIR=bin
SM_BIN=sm
SM_PKG=./cmd/sm
MS_BIN=ms
MS_PKG=./cmd/ms

# Release tooling. goreleaser is pinned so every release is built the same way.
GORELEASER_VERSION := v2.18.3
# version/VERSION is the single source of truth: embedded in both binaries
# (sm --version, ms --version) and checked against the release tag.
SM_VERSION = $(shell cat version/VERSION)

# Print the target list when make is invoked with no target.
.DEFAULT_GOAL := help

all: test build

build:
	mkdir -p $(BINDIR)
	$(GOBUILD) -o $(BINDIR)/$(SM_BIN) $(SM_PKG)
	$(GOBUILD) -o $(BINDIR)/$(MS_BIN) $(MS_PKG)

test: run-tests

run-tests:
	$(GOTEST) -v ./...

fmt:
	$(GOCMD) fmt ./...

vet:
	$(GOVET) ./...

# gofmt -l exits 0 even when it lists files, so the listing must be tested explicitly.
lint:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt: unformatted files:"; echo "$$unformatted"; exit 1; \
	fi
	$(GOVET) ./...

# Kept out of all/test/build because it needs the network and an installed tool.
vuln:
	@if command -v govulncheck >/dev/null 2>&1; then \
		govulncheck ./...; \
	else \
		echo "govulncheck not installed; install with:"; \
		echo "  $(GOCMD) $(VULN_INSTALL)"; \
		exit 1; \
	fi

deps:
	$(GOMOD) download
	$(GOMOD) tidy

# Install into Homebrew's bin when brew is on PATH, so a locally built sm/ms
# lands in the same directory a `brew install` would and wins name resolution
# there; otherwise fall back to ~/.local/bin. Evaluated lazily (=) so `brew`
# runs only for `make install`, never for build or the default help target.
BREW_PREFIX = $(shell command -v brew >/dev/null 2>&1 && brew --prefix)
INSTALLDIR = $(if $(BREW_PREFIX),$(BREW_PREFIX)/bin,$(HOME)/.local/bin)

# A brew-installed skills-mapper leaves sm/ms in brew's bin as symlinks into
# its read-only Cellar; go install would follow them and fail with "permission
# denied". Unlink the formula first (`brew link skills-mapper` restores it).
install:
	@if [ -n "$(BREW_PREFIX)" ] && brew list --formula skills-mapper >/dev/null 2>&1; then \
		echo "unlinking brew's skills-mapper so the local build can replace it"; \
		brew unlink skills-mapper; \
	fi
	GOBIN=$(INSTALLDIR) $(GOCMD) install $(SM_PKG) $(MS_PKG)
	@echo "installed sm and ms to $(INSTALLDIR)"

clean:
	$(GOCLEAN)
	rm -rf $(BINDIR) dist

# Installs goreleaser if it is missing. go is a base toolchain that needs a
# system-level choice (go.dev), so it is checked, not installed.
prereqs:
	@command -v $(GOCMD) >/dev/null || { echo "$(GOCMD) is required and not installed"; exit 1; }
	@command -v goreleaser >/dev/null || { \
		echo $(GOCMD) install github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION); \
		$(GOCMD) install github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION) || exit 1; \
		gobin=$$($(GOCMD) env GOBIN); gobin=$${gobin:-$$($(GOCMD) env GOPATH)/bin}; \
		command -v goreleaser >/dev/null || { echo "goreleaser installed to $$gobin, which is not on PATH"; exit 1; }; \
	}

# Everything a release would publish, built into dist/ from the working tree
# (.goreleaser.yaml). A snapshot takes no version from git, so version/VERSION
# is passed in.
snapshot: prereqs
	SM_VERSION=$(SM_VERSION) goreleaser release --snapshot --clean

deb: snapshot
	ls -l dist/*.deb

# Only from a clean checkout whose HEAD carries the vX.Y.Z tag matching
# version/VERSION, which is what --version reports. The token publishes the
# release and pushes the formula to gherlein/homebrew-tap. It comes from
# GITHUB_TOKEN if set, else from gh auth token, so a logged-in gh is all a
# release needs; HOMEBREW_TAP_TOKEN overrides it for the tap push only.
release: prereqs
	@git tag --points-at HEAD | grep -qx "v$(SM_VERSION)" || { \
		echo "HEAD must be tagged v$(SM_VERSION) (version/VERSION)"; exit 1; \
	}
	@token="$${GITHUB_TOKEN:-$$(gh auth token)}"; \
	test -n "$$token" || { echo 'no GitHub token: run gh auth login, or set GITHUB_TOKEN'; exit 1; }; \
	echo goreleaser release --clean; \
	GITHUB_TOKEN="$$token" HOMEBREW_TAP_TOKEN="$${HOMEBREW_TAP_TOKEN:-$$token}" goreleaser release --clean

help:
	@echo "skills-mapper (sm, ms) make targets:"
	@echo "  make build       - Build the sm and ms binaries into $(BINDIR)/"
	@echo "  make test        - Run all tests (alias for run-tests)"
	@echo "  make run-tests   - Run all tests"
	@echo "  make fmt         - Format code (go fmt)"
	@echo "  make vet         - Run go vet"
	@echo "  make lint        - Fail on unformatted files (gofmt -l), then go vet"
	@echo "  make vuln        - Run govulncheck (must be installed; not part of all/test)"
	@echo "  make deps        - Download and tidy dependencies"
	@echo "  make install     - Install sm and ms (Homebrew bin if present, else ~/.local/bin)"
	@echo "  make clean       - Remove build artifacts (bin/ and dist/)"
	@echo "  make prereqs     - Install goreleaser $(GORELEASER_VERSION) if missing"
	@echo "  make snapshot    - Local GoReleaser run into dist/: tarballs, .debs, formula; publishes nothing"
	@echo "  make deb         - .deb packages (amd64, arm64) in dist/, via snapshot"
	@echo "  make release     - Publish GitHub release + .debs + Homebrew formula for the vX.Y.Z tag at HEAD"
	@echo "  make all         - Run tests then build"
	@echo "  make help        - Show this help message"

.PHONY: all build test run-tests fmt vet lint vuln deps install clean prereqs snapshot deb release help
