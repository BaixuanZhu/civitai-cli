# Portability probe (2026-12-04, probe reverted)

Goal: enumerate every compile blocker for GOOS=linux/darwin before planning.

## Method

`GOOS=<os> GOARCH=<arch> go build ./...` + `go vet ./...` on the clean HEAD
(v0.7.0), then temporary stub files to surface errors hidden behind the
first failure, then `git checkout` restore.

## Findings

1. `internal/env` — only `path_windows.go` exists, so linux/darwin fail at
   package load: "build constraints exclude all Go files". Exported API that
   main.go uses: `Persist(name, value string) error` (path_windows.go:62),
   `EnsureUserPath() error` (:217), `RemoveUserPath() error` (:251); imported
   at main.go:19, called at main.go:40 (`EnsureUserPath`) and main.go:89
   (`RemoveUserPath`, the unbootstrap path).
2. `internal/app/bootstrap.go:214-225` — `longPathName` calls Win32-only
   `syscall.UTF16PtrFromString` / `GetLongPathName` / `UTF16ToString`
   (undefined off Windows). Its caller `normalizePath` (:203-208) also
   hardcodes a `\` prefix separator (:197), a Windows-only assumption that
   compiles anywhere but is only meaningful on Windows.

No other blockers exist: with the two fixes stubbed, all targets pass.

## Verified fix sketch (3 files, ~50 lines)

- `internal/env/path_other.go` (`//go:build !windows`): no-op `Persist` /
  `EnsureUserPath` / `RemoveUserPath` returning nil.
- Move `longPathName` (and the `syscall` import) from bootstrap.go into
  `internal/app/longpath_windows.go` (`//go:build windows`).
- `internal/app/longpath_other.go` (`//go:build !windows`): return "".

## Verified result matrix (build + vet, including test files)

| target | result |
|---|---|
| linux/amd64 | OK |
| linux/arm64 | OK |
| darwin/amd64 | OK |
| darwin/arm64 | OK |
| windows/amd64 (regression) | OK |

## Related pre-existing assets

- `internal/console/mode_other.go`, `internal/report/width_other.go`:
  existing `_other.go` pattern to imitate.
- `internal/upgrade/upgrade.go:66-68` `expectedAssetName()` already emits
  `civitai-cli-{runtime.GOOS}-{runtime.GOARCH}.zip`; extraction is
  `archive/zip` (:394-430). Unix zips under this naming need no upgrade
  code change.
- Makefile:18-23 already parameterizes GOOS/GOARCH; hardcodes: `.exe` in
  `TARGET` (:23), `-windows-` in the zip output name (:100).

## Not probed (implementation-time verification)

- Running the test suite on unix (CI runners) — may surface Windows path
  assumptions in tests; vet only proves compilation.
- upgrade's rename-swap on macOS (expected to work: POSIX rename over a
  running binary; curl-downloaded binaries carry no quarantine xattr).

## Plan-review addendum: upgrade runtime blockers (2026-12-04)

The compile probe did not exercise archive extraction or replacement. A
subsequent read of the actual upgrade path found two independent unix
runtime blockers:

1. `internal/upgrade/upgrade.go:42-43` hardcodes `exeName = "civ.exe"`, and
   `extractSingleExe` matches that value at :407. The planned unix archives
   contain `civ`, so extraction would fail before the rename.
2. Extraction creates the replacement with `os.CreateTemp` at :410 and never
   calls `Chmod`. On unix the renamed replacement therefore lacks executable
   bits. `scripts/zipfile/main.go:57` also pins archive entries to `0644`;
   leaving that deterministic packager unchanged is safe only if both
   consumers (`install.sh` and `civ upgrade`) apply executable permissions.

These are portability gates owned by child 1, not packaging logic entering
business code. Required coverage is entry name, executable mode, swap,
rollback, and stale-bak cleanup on linux/darwin. The release-layer smoke
must additionally execute the real download/checksum/upgrade path against a
published rehearsal asset. The earlier claim that unix upgrade needs no
business-code change is superseded; all compile-probe results above remain
valid.
