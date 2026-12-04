# Cross-platform distribution: macOS/Linux builds and an independent packaging layer

## Goal

Extend civ distribution from Windows-only to macOS and Linux: portability
gates in the Go tree, a fully decoupled packaging layer (unix archives +
`install.sh`), release/CI matrix coverage, and a documented distribution
playbook that makes the next platform cheap.

## User Value

macOS/Linux users get the same one-line install, checksum-verified download,
and `civ upgrade` self-update experience Windows users already have. The
project gains a repeatable distribution playbook, and business code stays
packaging-agnostic.

## Confirmed Facts (repository evidence, 2026-12-04)

- **Compile blockers (probed, probe reverted):** exactly two. (1)
  `internal/env` contains only `path_windows.go`, so `GOOS=linux/darwin go
  build ./...` fails with "build constraints exclude all Go files";
  `main.go:19,40,89` imports it (`EnsureUserPath`, `RemoveUserPath`;
  `Persist` at path_windows.go:62). (2) `internal/app/bootstrap.go:214-225`
  `longPathName` calls Win32-only `syscall.UTF16PtrFromString /
  GetLongPathName / UTF16ToString`. With a 3-file fix (`longpath_windows.go`
  + `longpath_other.go` + `env/path_other.go`), `go build ./... && go vet
  ./...` passes on linux/amd64, linux/arm64, darwin/amd64, darwin/arm64,
  windows/amd64 (vet type-checks test files too).
- **`internal/upgrade` asset selection is platform-parameterized, but two
  unix runtime blockers remain:** `expectedAssetName()` returns
  `civitai-cli-{GOOS}-{GOARCH}.zip` (internal/upgrade/upgrade.go:65-69), so
  the release asset convention needs no fork. However `exeName` is hardcoded
  to `civ.exe` (upgrade.go:42-43) and `extractSingleExe` matches that name
  (upgrade.go:394-430), while the unix zip contract contains `civ`.
  Extraction also uses `os.CreateTemp` without a chmod (upgrade.go:410), so
  the replacement would not be executable on unix. Child 1 must add minimal
  executable-name and executable-mode portability gates plus tests; the
  earlier "zero upgrade business changes" assumption is withdrawn.
- **Archive format remains zip:** changing to tar.gz would require a second
  downloader/extractor contract and deterministic packager without solving
  the two portability gates above. `scripts/zipfile` deliberately stays
  unchanged; its pinned `0644` entry mode (scripts/zipfile/main.go:52-58) is
  supplemented by `install.sh` and `civ upgrade` setting the installed/
  replacement binary executable on unix. Manual zip docs must include
  `chmod +x civ`.
- **Makefile** already parameterizes `GOOS ?= windows` / `GOARCH`
  (Makefile:18-23) but hardcodes `.exe` in `TARGET` (:23) and `-windows-` in
  the zip output name (:100).
- **`scripts/zipfile`** (70 lines) is the deterministic zip packager
  (entry metadata pinned to SOURCE_DATE_EPOCH) — reusable for unix zips
  unchanged.
- **release.yml:** one `windows-latest` job (unit-test gate with
  `CIV_TEST_REGISTRY=1`, `make build-dist` ×2 arches, NSIS installers,
  deterministic zips, `sha256sum` manifest, `attest-build-provenance`,
  softprops release upload with explicit file lists) plus an
  `ubuntu-latest` `verify-repro` job that rebuilds from the tag and compares
  hashes byte-for-byte. Release notes come from the CHANGELOG `## [x.y.z]`
  section via awk.
- **`install.ps1`** (244 lines): ASCII/BOM-less discipline,
  `CIV_INSTALLER_MIRROR` override, checksums.txt verification, per-user
  install, `HTTPS_PROXY`-native — the `install.sh` blueprint.
- **Bootstrap (PATH self-registration) is a Windows-registry concept**;
  `internal/env` is its only writer. Stubbing it no-op off Windows leaves
  PATH setup to the installer, matching how install.sh will work.
- `internal/console` and `internal/report` already ship `_windows/_other`
  file pairs; config/cache use `os.UserConfigDir`/`os.UserCacheDir`
  (portable: `~/.config/civ`, `~/.cache/civ`, macOS equivalents).
- README currently states "Platform: v1 is Windows-only".
- **macOS Gatekeeper:** curl-downloaded binaries do not receive the
  quarantine xattr, so a curl|sh-installed terminal binary needs no
  notarization (browser downloads would need `xattr -d`; document this).
  No platform code-signing is planned, matching the Windows stance
  (checksums + keyless attestation instead).

## Architecture Constraint (user-mandated)

The packaging layer is independent and must not couple into business code:

- Packaging concerns live in: `install.sh`, `scripts/` packaging helpers,
  installer assets, `.github/workflows/`, Makefile packaging targets, docs.
- Business packages (`internal/`) receive only minimal platform-portability
  gates following the existing `_windows.go`/`_other.go` build-tag pattern —
  no packaging logic, no new asset-name knowledge beyond the existing
  `upgrade.expectedAssetName` convention, no install-time behavior beyond no-op
  stubs.
- The asset naming contract `civitai-cli-{goos}-{goarch}.zip` containing one
  platform executable (`civ.exe` on Windows, `civ` elsewhere) is the single
  seam between packaging and `civ upgrade`; it already exists and must not
  fork per platform.

## Requirements

- **P-R1 — portability gates:** `env/path_other.go` no-op stubs;
  `longPathName` split into `longpath_windows.go` / `longpath_other.go`;
  build+vet green for windows/linux/darwin × amd64/arm64.
- **P-R2 — bootstrap semantics off Windows:** no PATH self-registration, no
  registry concepts; `unbootstrap` becomes a documented no-op; user-facing
  text (help/README) stays truthful per OS.
- **P-R3 — upgrade on unix:** platform-correct archive entry (`civ`, not
  `civ.exe`), executable replacement mode, download → checksum → extract →
  swap on linux+macOS (POSIX rename-over-running-binary), including `.bak`
  rollback and startup cleanup. Unit tests cover each mechanism on CI
  runners; a release-layer smoke covers the real published-asset flow.
- **P-R4 — unix archives:** deterministic
  `civitai-cli-{linux,darwin}-{amd64,arm64}.zip` via `scripts/zipfile`
  (single `civ` binary inside, no `.exe` suffix on unix); Makefile `zip` /
  `build-dist` targets generalized (GOOS in artifact name, no hardcoded
  `.exe`).
- **P-R5 — `install.sh`:** ASCII-only, `curl | sh`-safe, platform/arch
  detection via `uname`, checksums.txt verification that fails closed,
  per-user default prefix `~/.local/bin` (overridable), PATH guidance when
  the prefix is not on PATH, `CIV_INSTALLER_MIRROR` parity with
  install.ps1, proxy env honored. A hermetic fake-release harness runs in
  both unix CI legs without compiling business code or using a real HOME.
- **P-R6 — release pipeline:** build and publish all six archives (+ two
  Windows setup exes), one checksums.txt covering all eight binary assets,
  attestation covering those same eight binaries, release asset list including
  `install.sh`; `verify-repro` extended to the unix targets; ubuntu/macOS smoke
  jobs install the published tag and exercise a real old-version → rehearsal
  upgrade.
- **P-R7 — CI guard:** ci.yml gains a cross-platform matrix (build+vet for
  all six targets; `go test ./...` on ubuntu-latest and macos-latest) so
  cross-platform breakage fails PRs — the permanent guard for the
  historical "cmd package Linux cross-compile broken" class.
- **P-R8 — docs:** README per-OS install instructions and platform support
  statement, including `chmod +x civ` for manual unix zip installs; a
  distribution playbook (how a new platform is added end-to-end) capturing
  the 分发经验; CHANGELOG entry.
- **P-R9 — unix test runs:** `go test ./...` green on ubuntu and macOS
  runners; fix any Windows-path assumptions uncovered; registry-gated tests
  remain Windows-CI-only.

## Key Decisions

- **D-1 — channels (user, 2026-12-04):** zip + `install.sh` only. Homebrew,
  deb/rpm, AUR, Snap are out of scope; adding any of them later must not
  break the zip contract.
- **D-2 — archive format is zip (evidence-locked):** `upgrade.expectedAssetName`
  already speaks `civitai-cli-{goos}-{goarch}.zip` and extraction uses
  `archive/zip`. Zip still needs the minimal unix entry-name/mode portability
  gates in P-R3; tar.gz would additionally fork the download/extract contract
  and require a new deterministic packager, with no decoupling benefit.
- **D-3 — unix install prefix:** per-user `~/.local/bin` by default (no
  sudo), overridable; mirrors the project's per-user/no-admin Windows
  philosophy. PATH is the installer's job (script prints guidance), never
  the binary's — off Windows, bootstrap self-registration is a no-op.
- **D-4 — integrity story unchanged:** checksums.txt + keyless OIDC
  attestation for all platforms; no code signing/notarization (curl-installed
  terminal binaries carry no quarantine xattr).
- **D-5 — execution shape:** parent + two parallel children (portability/CI
  guard vs packaging/release), same disjoint-ownership pattern as the
  12-04 skill/compact wave; shared files (CHANGELOG, README top matter)
  belong to the parent integration pass.

## Out of Scope

- Homebrew tap, deb/rpm, AUR, Snap, or other package-manager channels (D-1).
- Code signing / notarization (D-4).
- FreeBSD or other OSes; changing the Windows install experience.
- tar.gz or any second archive format (D-2).

## Acceptance Criteria

- [ ] **AC1:** CI build+vet matrix green for windows/linux/darwin ×
  amd64/arm64.
- [ ] **AC2:** `go test ./...` green on ubuntu-latest and macos-latest.
- [ ] **AC3:** A release publishes all six zips + two setup exes +
  checksums.txt + install.sh; `sha256sum -c` passes; attestations verify
  for every zip and both setup exes.
- [ ] **AC4:** verify-repro reports hash match for every published zip
  target.
- [ ] **AC5:** `install.sh` on a clean Linux container and on macOS
  installs to `~/.local/bin`, verifies the checksum (tampered checksum
  fails closed), and `civ version` runs; PATH guidance prints when
  applicable.
- [ ] **AC6:** On Linux and macOS release runners, a disposable binary built
  from the tagged source with `VERSION=0.0.0` runs real `civ upgrade`
  against the published rehearsal release (a GitHub prerelease, discovered
  via the `CIV_UPGRADE_PRERELEASE` opt-in so `/releases/latest` keeps naming
  the last stable); download, checksum, extraction,
  replacement, and the post-upgrade `civ version` all succeed. This is the
  documented equivalent of an old→new unix release smoke and requires no
  pre-existing unix release.
- [ ] **AC7:** No packaging logic in `internal/` beyond the enumerated
  portability gates; asset naming remains single-sourced in
  `upgrade.expectedAssetName`.
- [ ] **AC8:** README + distribution playbook let a reader add a new
  platform end-to-end without reading workflow source.
