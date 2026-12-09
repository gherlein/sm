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
# Releases are tagged and pushed from this branch only.
RELEASE_BRANCH := main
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

# Installs the sm-cli skill this repository carries into SKILLS_DIR, which is
# required: a source checkout often holds an unreleased skill, and a silent
# default would overwrite the copy in the real store. FORCE=1 replaces a copy
# that differs. Run "sm install-skill" (no --dir) to use the default store.
install-skills: require-skills-dir build
	$(BINDIR)/$(SM_BIN) install-skill --dir "$(SKILLS_DIR)" $(if $(FORCE),--force)

require-skills-dir:
	@if [ -z "$(strip $(SKILLS_DIR))" ]; then \
		echo "SKILLS_DIR is required, for example: make install-skills SKILLS_DIR=~/skills" >&2; \
		exit 2; \
	fi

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

# The whole release from a clean, up-to-date $(RELEASE_BRANCH) checkout: tags HEAD
# v<version/VERSION> (reusing that tag only if it already points at HEAD),
# pushes the branch and the tag, then publishes with goreleaser. The version
# is not bumped here: set version/VERSION and commit first. The token
# publishes the release and pushes the formula to gherlein/homebrew-tap. It
# comes from GITHUB_TOKEN if set, else from gh auth token, so a logged-in gh
# is all a release needs; HOMEBREW_TAP_TOKEN overrides it for the tap push
# only. The token lines are silent (@) so it never reaches make's output.
# make release runs itself under withgh when it is installed: one YubiKey PIN
# and touch loads the GitHub token, and git reaches github.com over HTTPS
# with it, so the fetch and push need no SSH touch each.
WITHGH := $(if $(_WITHGH),,$(shell command -v withgh 2>/dev/null))

release: prereqs
ifneq ($(WITHGH),)
	@$(WITHGH) $(MAKE) --no-print-directory release
else
	@test -z "$$(git status --porcelain)" || { echo "working tree is not clean: commit or stash first"; exit 1; }
	@test "$$(git rev-parse --abbrev-ref HEAD)" = "$(RELEASE_BRANCH)" || { echo "releases are made from $(RELEASE_BRANCH); switch to it first"; exit 1; }
	git fetch --quiet --tags origin $(RELEASE_BRANCH)
	@git merge-base --is-ancestor origin/$(RELEASE_BRANCH) HEAD || { echo "HEAD is behind origin/$(RELEASE_BRANCH): pull first"; exit 1; }
	@tag=v$(SM_VERSION); \
	if git rev-parse --quiet --verify "refs/tags/$$tag" >/dev/null; then \
		test "$$(git rev-list -n 1 "$$tag")" = "$$(git rev-parse HEAD)" || { \
			echo "tag $$tag already exists on another commit: bump version/VERSION"; exit 1; \
		}; \
		echo "tag $$tag already points at HEAD"; \
	else \
		echo git tag -a "$$tag" -m "skills-mapper $(SM_VERSION)"; \
		git tag -a "$$tag" -m "skills-mapper $(SM_VERSION)"; \
	fi
	git push origin $(RELEASE_BRANCH) v$(SM_VERSION)
	@token="$${GITHUB_TOKEN:-$$(gh auth token)}"; \
	test -n "$$token" || { echo 'no GitHub token: run under withgh, or set GITHUB_TOKEN'; exit 1; }; \
	echo goreleaser release --clean; \
	GITHUB_TOKEN="$$token" HOMEBREW_TAP_TOKEN="$${HOMEBREW_TAP_TOKEN:-$$token}" goreleaser release --clean
	@$(MAKE) --no-print-directory upgrade-help
endif

# How to move a machine to the release just published (make release runs it
# last; run it alone any time). Uses version/VERSION, so it names the exact
# .deb that goreleaser uploaded.
upgrade-help:
	@echo ""
	@echo "Released skills-mapper $(SM_VERSION). To upgrade a host:"
	@echo ""
	@echo "  Debian/Ubuntu (.deb):"
	@echo "    arch=\$$(dpkg --print-architecture)   # amd64 or arm64"
	@echo "    curl -fLO https://github.com/gherlein/sm/releases/download/v$(SM_VERSION)/skills-mapper_$(SM_VERSION)_linux_\$${arch}.deb"
	@echo "    sudo apt install ./skills-mapper_$(SM_VERSION)_linux_\$${arch}.deb"
	@echo ""
	@echo "  Homebrew:"
	@echo "    brew update && brew upgrade skills-mapper"
	@echo "    (first install: brew tap gherlein/tap && brew trust gherlein/tap && brew install skills-mapper)"
	@echo ""
	@echo "  Then check:  sm --version   # sm $(SM_VERSION)"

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
	@echo "  make install-skills SKILLS_DIR=DIR [FORCE=1] - Install the sm-cli skill into DIR (SKILLS_DIR required)"
	@echo "  make clean       - Remove build artifacts (bin/ and dist/)"
	@echo "  make prereqs     - Install goreleaser $(GORELEASER_VERSION) if missing"
	@echo "  make snapshot    - Local GoReleaser run into dist/: tarballs, .debs, formula; publishes nothing"
	@echo "  make deb         - .deb packages (amd64, arm64) in dist/, via snapshot"
	@echo "  make release     - Tag HEAD v<version/VERSION>, push main + tag, publish release + .debs + formula"
	@echo "  make upgrade-help - Print how to upgrade a host to v<version/VERSION> (.deb and Homebrew)"
	@echo "  make all         - Run tests then build"
	@echo "  make help        - Show this help message"

.PHONY: all build test run-tests fmt vet lint vuln deps install install-skills require-skills-dir clean prereqs snapshot deb release upgrade-help help
