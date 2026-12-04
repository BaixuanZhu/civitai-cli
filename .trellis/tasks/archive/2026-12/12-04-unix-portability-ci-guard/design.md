# Technical Design — unix portability gates and CI guard

## File-Level Plan

### internal/env

- New `path_other.go` (`//go:build !windows`): no-op `Persist`,
  `EnsureUserPath`, `RemoveUserPath`, each with a doc comment stating that
  off Windows, PATH setup belongs to the installer or the user's shell
  profile. Mirrors the probe-verified stub.

### internal/app

- `longpath_windows.go` (`//go:build windows`): receives `longPathName`
  verbatim from bootstrap.go (with the `syscall` import).
- `longpath_other.go` (`//go:build !windows`): `longPathName` returns "";
  also declares `bootstrapSupported = false` (Windows file declares
  `true`). Keeping the const beside longPathName gives one obvious pair to
  extend for a future OS family.
- `bootstrap.go`: drop the moved function and the `syscall` import;
  `BootstrapEnabled()` gains an early `if !bootstrapSupported { return
  false }` with a comment explaining that PATH self-registration is a
  Windows concept and off Windows the installer owns PATH. Everything
  else (volatile-dir guard, normalizePath) stays Windows-relevant by
  construction and untouched.

### main.go

- The `unbootstrap` dispatch path: when `!bootstrapSupported` (re-exported
  or queried via an app-level helper, e.g. `app.BootstrapSupported()`),
  print `civ: nothing to do on this platform (PATH self-registration is
  Windows-only)` to stderr and exit 0. Windows path unchanged.

### internal/upgrade

- Add a small platform file pair for the executable name: Windows retains
  `exeName = "civ.exe"`; `!windows` uses `exeName = "civ"`. Remove the
  hardcoded constant from upgrade.go. This is executable portability, not
  packaging-channel knowledge; `expectedAssetName` remains the only release
  asset-name convention.
- On `!windows`, chmod the extracted temp binary to `0755` before
  `replaceExeAt`; the Windows helper is a no-op. Keep `scripts/zipfile`
  unchanged (`0644` entries are intentional and deterministic). Use a
  platform helper beside the executable-name pair so extraction has no
  runtime.GOOS condition sprinkled through the flow.
- New runner-level tests (temp dirs only) cover: extraction selects `civ` on
  unix / `civ.exe` on Windows; the unix result has executable bits;
  `replaceExeAt` swaps a fake binary; injected failure restores the `.bak`;
  `CleanupStaleBak` removes leftovers. The real download/API/upgrade smoke
  belongs to child 2's release workflow, not these unit tests.

## CI Design (ci.yml additions)

```yaml
  cross-build:
    runs-on: ubuntu-latest
    strategy:
      matrix:
        goos: [windows, linux, darwin]
        goarch: [amd64, arm64]
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with: { go-version-file: go.mod, cache: true }
      - run: GOOS=${{ matrix.goos }} GOARCH=${{ matrix.goarch }} go build ./...
      - run: GOOS=${{ matrix.goos }} GOARCH=${{ matrix.goarch }} go vet ./...

  test-unix:
    runs-on: ${{ matrix.os }}
    strategy:
      matrix:
        os: [ubuntu-latest, macos-latest]
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with: { go-version-file: go.mod, cache: true }
      - run: go test ./...
```

`CIV_TEST_REGISTRY` is never set in these jobs, so registry-gated tests
keep skipping exactly as they do locally. Existing jobs are untouched.

## Test-Portability Fix Policy

Fix forward, minimal diffs, Windows pinned: each fix must leave the
existing Windows suite green (run locally) and state in its commit/task
notes which unix failure it addresses. Likely candidates (from reading,
not yet observed): path-separator literals in test fixtures, `os.TempDir`
assumptions, `.exe` suffix expectations, console-mode tests already
gated. Anything larger than a mechanical fix is reported to the parent
before proceeding.

## Rollback

All changes are additive build-tag files plus small bootstrap.go, main.go,
and upgrade.go edits and CI yaml; `git revert` restores v0.7.0 behavior
exactly. No user data is touched on any platform.
