# civitai-cli Makefile — M1 base targets + M4 release infrastructure.
# Usage: make <target>   (requires GNU Make; bundled with Git Bash / MinGW / WSL)

# ---- Variables ----
BINARY  := civ
# PRODUCT prefixes the release artifacts (zip / setup exe), distinct from
# BINARY (the exe inside them): civitai-cli-<goos>-<goarch>.zip contains one
# civ binary (civ.exe on Windows, civ elsewhere).
PRODUCT := civitai-cli
# Version: prefers git describe (tag or commit); falls back to the default.
# Injected via ldflags into internal/app.Version at build time; no version
# literal is hardcoded in the source.
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')
ifeq ($(VERSION),)
VERSION := 0.1.0-dev
endif

DIST   := dist
GOOS   ?= windows
# Target arch: defaults to the host (go env GOARCH); cross-compile ARM64 with
# make build GOARCH=arm64.
GOARCH ?= $(shell go env GOARCH)
# Executable suffix per platform: .exe on Windows, empty elsewhere.
BIN_EXT := $(if $(filter windows,$(GOOS)),.exe,)
# Per-platform output dir. Windows keeps the historical dist/<arch> layout --
# that exact path is a contract with the NSIS installer and verify-repro --
# while unix targets use dist/<goos>-<goarch> so multi-platform builds never
# clobber each other.
DIST_DIR := $(if $(filter windows,$(GOOS)),$(DIST)/$(GOARCH),$(DIST)/$(GOOS)-$(GOARCH))
TARGET := $(DIST_DIR)/$(BINARY)$(BIN_EXT)

# Reproducible-build flags: no CGO, trimmed paths, no VCS stamping; the version
# is injected explicitly so builds carry the git-describe stamp. CGO_ENABLED=0
# and -buildvcs=false pin the remaining nondeterminism (cgo toolchain paths,
# .git state) so the same source + toolchain always builds byte-identical exes.
LDFLAGS := -s -w -X civitai-cli/internal/app.Version=$(VERSION)
# Dev builds additionally inject Bootstrap=off: dist/ dev binaries skip the
# silent bootstrap at startup (no user PATH writes), keeping the environment
# clean; release builds (build-dist) omit this flag so PATH self-bootstrap runs.
LDFLAGS_DEV := $(LDFLAGS) -X civitai-cli/internal/app.Bootstrap=off
BUILD_FLAGS := -trimpath -buildvcs=false

# Windows resources (app icon group + VERSIONINFO) are generated at build
# time from the committed icon frames: the fixed-file version and the
# prerelease flag depend on VERSION, so a committed .syso would drift from
# `civ version`. The object is named rsrc_windows_<arch>.syso on purpose --
# the go tool links a .syso from the main package directory only for the
# matching GOOS/GOARCH, and `make build` deletes it right after `go build`
# so no stale object is picked up by a later plain `go build .`. Empty on
# non-Windows targets: those builds stay byte-for-byte resource-less.
RSRC := $(if $(filter windows,$(GOOS)),rsrc_windows_$(GOARCH).syso,)
RSRC_GEN := env -u GOOS -u GOARCH go run ./scripts/rsrc -icons assets/icon/png -format syso -arch $(GOARCH) -version $(VERSION) -out $(RSRC)

# SOURCE_DATE_EPOCH pins zip entry timestamps to the commit time (fixed fallback
# outside git), so the same commit always zips to the same bytes on any machine
# — the reproducibility contract. Export it to override (reproducible-builds.org
# convention).
SOURCE_DATE_EPOCH ?= $(shell git log -1 --pretty=%ct 2>/dev/null || echo 946684800)

.PHONY: help build build-dist test test-race vet fmt tidy run clean zip zips-unix installer installer-only release dist-all integration icon

help:
	@echo "civitai-cli build targets:"
	@echo "  build          dev build (Bootstrap=off, no PATH writes) -> $(TARGET)"
	@echo "  build-dist     release-flavor build (Bootstrap on) -> $(TARGET)"
	@echo "  test           run unit tests (zero network: httptest + fixtures)"
	@echo "  test-race      run unit tests with the race detector"
	@echo "  vet            run go vet"
	@echo "  fmt            gofmt -w ."
	@echo "  tidy           go mod tidy"
	@echo "  run            build then run: make run ARGS='search anima'"
	@echo "  icon           re-render the icon frames (needs Node) and regenerate assets/icon/civ.ico"
	@echo "  zip            deterministic zip of the already-built exe (no rebuild)"
	@echo "  zips-unix      build+zip all four unix targets (linux/darwin x amd64/arm64)"
	@echo "  installer      build NSIS setup exe -> $(DIST)/$(PRODUCT)-windows-<arch>-setup.exe"
	@echo "  installer-only package setup exe from the already-built exe (no rebuild)"
	@echo "  release        build portable zip + checksums.txt -> $(DIST)/"
	@echo "  dist-all       build both release assets (current GOARCH)"
	@echo "  integration    online smoke vs live Civitai API (needs scripts/integration-test.sh)"
	@echo "  clean          remove $(DIST)/"

# ---- Build (dev: bootstrap off, no user PATH pollution) ----
# On Windows the resource object is generated first and removed again after
# go build, also when go build fails (the `{ ...; exit $status; }` group
# keeps the build's exit status). RSRC is empty elsewhere, so both $(if)
# wrappers expand to nothing and the go build line runs exactly as before.
# env -u is mandatory for the same reason as in `zip`: the generator must run
# on the host, not be cross-compiled by an exported command-line GOARCH.
build:
	@mkdir -p $(DIST_DIR)
	$(if $(RSRC),$(RSRC_GEN) && {) CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(BUILD_FLAGS) -ldflags "$(LDFLAGS_DEV)" -o $(TARGET) . $(if $(RSRC),; status=$$?; rm -f $(RSRC); exit $$status; },)

# ---- Build (release flavor: bootstrap on, for release packaging and the installers) ----
build-dist:
	@mkdir -p $(DIST_DIR)
	$(if $(RSRC),$(RSRC_GEN) && {) CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o $(TARGET) . $(if $(RSRC),; status=$$?; rm -f $(RSRC); exit $$status; },)

# ---- Maintainer: re-render the icon frames and civ.ico (needs Node) ----
# Run only after changing assets/icon/*.svg: it rewrites the committed PNG
# frames with scripts/icon/render.mjs (@resvg/resvg-js, pinned in
# scripts/icon/package-lock.json) and then rebuilds civ.ico through the same
# generator the build uses, so the .ico and the frames cannot drift (the
# staleness guard in scripts/rsrc/main_test.go compares them).
icon:
	npm --prefix scripts/icon ci
	node scripts/icon/render.mjs
	env -u GOOS -u GOARCH go run ./scripts/rsrc -icons assets/icon/png -format ico -out assets/icon/civ.ico

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

tidy:
	go mod tidy

run: build
	./$(TARGET) $(ARGS)

clean:
	rm -rf $(DIST)

# ---- Deterministic zip of the already-built exe (no rebuild) ----
# Packages the existing $(TARGET) via scripts/zipfile, which pins
# every entry header field instead of Compress-Archive's local-time timestamps.
# Archive entries stay mode 0644 on purpose (deterministic bytes): consumers
# own the executable bit -- install.sh installs -m 0755 and `civ upgrade`
# chmods after extraction.
# The packager itself must run on the HOST arch: command-line make variables
# (GOARCH=arm64) are exported to recipes, which would cross-compile `go run`
# too and break on the runner (env -u strips them so go falls back to host defaults).
zip:
	@env -u GOOS -u GOARCH go run ./scripts/zipfile -out $(DIST)/$(PRODUCT)-$(GOOS)-$(GOARCH).zip -epoch $(SOURCE_DATE_EPOCH) $(TARGET)

# ---- One-shot: build + zip the four unix release archives ----
# Each target builds into its own dist/<goos>-<goarch>/ dir, so the loop never
# clobbers; the zip name resolves to $(PRODUCT)-<goos>-<goarch>.zip, matching
# what internal/upgrade's expectedAssetName and install.sh request per
# platform. Windows is deliberately excluded: its flow (build-dist x2 +
# installer-only x2 + zip x2) is driven step-by-step by the release workflow.
zips-unix:
	@for goos in linux darwin; do \
		for goarch in amd64 arm64; do \
			$(MAKE) build-dist GOOS=$$goos GOARCH=$$goarch || exit 1; \
			$(MAKE) zip GOOS=$$goos GOARCH=$$goarch || exit 1; \
		done; \
	done

# ---- For releases: portable zip + checksums.txt ----
# checksums.txt uses GNU coreutils sha256sum format; file names carry no path
# prefix (matching upgrade's parseChecksum bare-filename convention). All zips
# under dist/ are listed, so building both arches and re-running this target
# merges them into one checksum manifest.
release: build-dist zip
	@cd $(DIST) && sha256sum $$(ls *.zip) > checksums.txt

# ---- NSIS installer (requires makensis on PATH: scoop install nsis / choco install nsis) ----
# Output: dist/civitai-cli-windows-$(GOARCH)-setup.exe (double-click setup
# wizard; upload alongside the portable zip on the GitHub Release). The
# installer stub is x86 and runs under emulation on ARM64, while dropping the
# native $(GOARCH) exe.
installer: build-dist installer-only

# Package the setup exe from the already-built exe (no rebuild), so CI can
# build once, then package both artifacts from the same build. The /D flags
# are not POSIX paths, so MSYS_NO_PATHCONV=1 stops Git Bash / MSYS from mangling them.
installer-only:
	@MSYS_NO_PATHCONV=1 makensis /DAPP_VERSION=$(VERSION) /DAPP_ARCH=$(GOARCH) installer/$(PRODUCT).nsi

# ---- One-shot: build all release assets for the current GOARCH ----
dist-all: installer release

# ---- Online integration smoke (live Civitai API, anonymous) ----
# The script exports CIV_NO_BOOTSTRAP=1 / CIV_NO_CACHE=1 itself, so the test
# binary never touches the user PATH/registry or replays cached responses
# (cache replay would mask upstream API drift — this is the drift canary).
# NOTE: scripts/integration-test.sh lands after M3 (sync command); until then
# this target fails at the bash step.
integration: build
	@bash scripts/integration-test.sh $(TARGET)