# Unix portability gates and cross-platform CI guard

## Goal

Make the civ binary build, vet, and test cleanly on linux and darwin, make
bootstrap/PATH semantics truthful off Windows, make upgrade extraction and
replacement executable on POSIX, prove the swap mechanics, and install a
permanent CI guard so cross-platform breakage fails future PRs.

## User Value

This is the business-side half of multi-OS distribution: without it no
unix artifact can exist, and without the CI guard the historical "Linux
cross-compile broken" class of regression (fixed here for the second time)
would keep recurring silently.

## Confirmed Facts

- Parent research `../12-04-cross-platform-distribution/research/portability-probe.md`
  (probed 2026-12-04, reverted): exactly two compile blockers —
  `internal/env` (all files `_windows.go`; API `Persist`/`EnsureUserPath`/
  `RemoveUserPath` used by main.go:40,89) and
  `internal/app/bootstrap.go:214-225` `longPathName` (Win32-only syscalls;
  caller `normalizePath` also assumes `\`). With the 3-file fix, build+vet
  pass on linux/amd64, linux/arm64, darwin/amd64, darwin/arm64 and
  windows/amd64.
- `internal/console/mode_other.go` and `internal/report/width_other.go`
  are the existing `_other.go` pattern to imitate.
- Bootstrap (PATH self-registration) is a Windows-registry concept;
  off Windows, `internal/env` stubs make it a no-op, so the volatile-dir
  guard and `CIV_NO_BOOTSTRAP` become Windows-only concerns.
- `internal/upgrade` swaps via same-volume rename + `.bak` rollback, and
  POSIX allows rename over a running binary. Plan review found two additional
  unix blockers invisible to the compile probe: `exeName` is hardcoded to
  `civ.exe` (upgrade.go:42-43, matched at :407) although unix zips contain
  `civ`, and `os.CreateTemp` extraction (:410) never applies an executable
  mode. Both need minimal portability gates and runner tests; POSIX swap
  mechanics still need testing rather than assumption.
- vet type-checks test files, so the probe already proves tests compile on
  unix; whether they PASS on unix is unknown until a runner executes them.

## Requirements

- **C1-R1 — portability gates:** add `internal/env/path_other.go`
  (`//go:build !windows`, no-op `Persist`/`EnsureUserPath`/
  `RemoveUserPath` with doc comments); move `longPathName` into
  `internal/app/longpath_windows.go` and add `longpath_other.go`
  returning "". Follow the existing `_windows/_other` file-pair pattern.
- **C1-R2 — bootstrap GOOS gate:** introduce a per-platform
  `bootstrapSupported` const (true on Windows, false elsewhere) that
  short-circuits `BootstrapEnabled()` to false off Windows; `civ
  unbootstrap` off Windows prints a one-line "nothing to do on this
  platform" note to stderr and exits 0. Windows behavior byte-identical.
- **C1-R3 — upgrade portability and mechanics on POSIX:** replace the
  hardcoded `civ.exe` entry name with a `_windows/_other` pair (`civ.exe` /
  `civ`); on unix, chmod the extracted replacement to `0755` before the swap
  while Windows remains a no-op. Add runner-level tests for entry selection,
  executable mode, `replaceExeAt`, `.bak` rollback, and `CleanupStaleBak` in
  temp dirs. Record any further delta found; no broader production redesign.
- **C1-R4 — CI guard (ci.yml):** new `cross-build` job (matrix
  goos ∈ {windows, linux, darwin} × goarch ∈ {amd64, arm64} on
  ubuntu-latest: `go build ./... && go vet ./...`) and new `test-unix`
  job (matrix [ubuntu-latest, macos-latest]: `go test ./...`). Existing
  Windows CI job and the `CIV_TEST_REGISTRY` gating are unchanged.
- **C1-R5 — unix test fixes:** fix whatever the first unix `go test` run
  surfaces (path separators, TempDir assumptions, Windows-only
  expectations), keeping Windows behavior pinned by the existing suite.
- **C1-R6 — truthful text:** user-facing text that mentions PATH
  self-registration (main.go usage Environment block, bootstrap guard
  spec references) stays accurate per OS; changes are minimal and
  reviewed by the parent.

## Acceptance Criteria

- [ ] **C1-AC1 (R1, R2):** build+vet green for all six GOOS/GOARCH
  targets locally and in the new CI `cross-build` job;
  `BootstrapEnabled()` is false off Windows by construction (unit test);
  `civ unbootstrap` off Windows exits 0 with the note (unit test with
  the seam, not a real unix run).
- [ ] **C1-AC2 (R4):** ci.yml contains the cross-build matrix (6 legs)
  and the test-unix matrix (2 legs); a deliberate breakage experiment
  (or careful review) shows the guard would fail the PR.
- [ ] **C1-AC3 (R5):** `go test ./...` passes on ubuntu-latest and
  macos-latest runners (evidenced by CI runs on the PR/push).
- [ ] **C1-AC4 (R3):** upgrade extraction selects the platform-correct entry,
  the unix replacement has executable bits, and swap/rollback/cleanup tests
  pass on linux and macOS runners; any further behavioral delta is documented
  in the task research notes.
- [ ] **C1-AC5 (R6):** grep-level review shows no stale "registers into
  user PATH" claims applying to unix; Windows text unchanged.
- [ ] **C1-AC6:** no packaging knowledge enters `internal/` (no asset
  names, channels, mirrors, or script references beyond the pre-existing
  upgrade conventions) — parent AC7 depends on this.

## Out of Scope

- Makefile/install.sh/release.yml/README (child 2), CHANGELOG (parent).
- Actually running `civ upgrade` end-to-end against real releases
  (child 2's release-workflow smoke, reviewed and verified by the parent).
- FreeBSD or other OSes; package-manager channels.
