# Embed app icon and version info in civ.exe

## Goal

`civ.exe` currently ships with no Windows resources at all: Explorer, Start
menu search, the taskbar, and Add/Remove Programs all fall back to the
generic console-application icon, and Start shows the placeholder description
"Run command". Give the binary its own identity (icon + real version
metadata) and give the NSIS setup/uninstaller the same icon, without breaking
the reproducible-build contract.

## Requirements

### Icon design (approved direction: "C + prompt")

- Dark glass tile (`#1C2340` -> `#0B0F1F`, hairline light border); a cyan ->
  violet -> pink gradient **c** ring; a white `❯` prompt chevron nested in
  the opening. (First cut -- blue tile, white ring, gradient chevron -- was
  rejected by the user as ugly on 2026-12-19 and redone.)
- Works on both light and dark Windows themes (the tile guarantees contrast).
- Two artworks: master (32px and up, thin rounded chevron) and small
  (16/20/24px, solid bold chevron) -- the thin stroke smears below 24px.
- Vector sources are committed; raster frames are committed PNGs (the Go
  build cannot rasterize SVG and must not depend on Node).

### Binary resources

- R1. `civ.exe` built through the Makefile for Windows carries an icon group
  (16, 20, 24, 32, 48, 64, 256px) and a `VERSIONINFO` block.
- R2. `VERSIONINFO` strings: FileDescription
  `civitai-cli - Civitai CLI (search, inspect, vet models)`, FileVersion /
  ProductVersion = the build VERSION, ProductName `civitai-cli`, CompanyName
  / copyright = `BaixuanZhu`, InternalName `civ`, OriginalFilename `civ.exe`;
  numeric FILEVERSION derived from the leading `major.minor.patch`;
  prerelease flag set when VERSION carries a suffix (rc, dev, `-N-g<sha>`,
  bare sha).
- R3. The resource object (`.syso`) is generated at build time from the
  committed frames with a standard-library-only Go tool: no new `go.mod`
  dependency, no external tool (no windres / goversioninfo / rsrc binary),
  no committed `.syso`.
- R4. Non-Windows targets are byte-for-byte unaffected.

### Installer and CI

- R5. NSIS setup exe and uninstaller use the same icon.
- R6. CI gains a guard that the Makefile-built Windows exe really contains
  the icon and the version metadata (so a silent resource regression fails
  the PR instead of shipping a faceless exe).
- R7. Reproducibility is preserved: same source + toolchain + VERSION yields
  byte-identical `civ.exe` on any host OS (the `verify-repro` contract), and
  two consecutive local builds hash identically.

### Documentation

- R8. README (Building from source), CHANGELOG `[0.8.0]`, and
  `docs/distribution-playbook.md` describe the new piece; README shows the
  icon.

## Constraints

- Zero third-party Go modules; all-English code/comments/output.
- No change to the console subsystem, manifest, CLI surface, exit codes,
  `civ upgrade`, or `install.ps1` / `install.sh`. `scripts/integration-test.sh`
  is untouched (no CLI-surface change).
- No committed binary larger than the icon frames themselves; the generator
  and its tests run offline on every CI leg (windows/ubuntu/macos).
- Dev builds with a non-semver VERSION (bare sha from a shallow checkout)
  must still build.

## Acceptance Criteria

- [ ] AC1. `make build` on Windows: `dist/amd64/civ.exe` has a non-empty
      VersionInfo (FileDescription as above), and an extracted associated
      icon renders as the C+prompt mark at 16/32/256px.
- [ ] AC2. `make build GOARCH=arm64` links the arm64 resource object (PE
      header machine `0xAA64`, `.rsrc` section present).
- [ ] AC3. Two runs of `make build-dist VERSION=0.8.0` produce identical
      SHA-256; no `.syso` is left in the repo root afterwards.
- [ ] AC4. `GOOS=linux` / `GOOS=darwin` builds hash identically to the
      pre-change binaries at the same commit content (no resource section).
- [ ] AC5. `makensis` builds the installer from the new `.nsi`; setup and
      uninstaller show the icon.
- [ ] AC6. `scripts/rsrc` unit tests cover positive paths and expected
      failures (missing/wrong-size/corrupt frame, bad arch, version component
      overflow, empty input): errors are returned, no output file is written;
      plus a staleness guard proving the committed `civ.ico` and PNG frames
      match what the generator produces.
- [ ] AC7. `go vet ./... && go test ./... && go test -race ./...` green;
      CI resource guard step present and passing.
- [ ] AC8. Docs updated (README, CHANGELOG, playbook) and spec updated.

## Out of Scope

- Code signing; macOS `.icns` / Linux desktop entries (terminal tools there
  have no embedded icon); forcing a refresh of the user's Windows icon cache
  after `civ upgrade` (documented as a user-side step instead).
