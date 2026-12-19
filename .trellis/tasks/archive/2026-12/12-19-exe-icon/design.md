# Design: app icon + version resources for civ.exe

Byte-level formats and verified facts: `research/windows-resources.md`.
Artwork geometry and frame table: `research/icon-design.md`.

## D1. Repository layout

```
assets/icon/civ.svg            master artwork (frames 32/48/64/256)
assets/icon/civ-small.svg      small artwork (frames 16/20/24)
assets/icon/png/civ-<N>.png    committed rendered frames, N in {16,20,24,32,48,64,256}
assets/icon/civ.ico            committed multi-size ICO (NSIS input; generated, test-guarded)
scripts/icon/render.mjs        SVG -> PNG renderer (dev-only, @resvg/resvg-js)
scripts/icon/package.json      pins the renderer dependency (not a Go module concern)
scripts/rsrc/main.go           stdlib generator: frames -> ICO file | COFF .syso
scripts/rsrc/main_test.go      unit tests + staleness guards
```

`assets/` is a new top-level directory because the artwork is a product
asset (README logo, future store/marketplace listing), not build tooling.
`scripts/rsrc` follows the `scripts/zipfile` precedent: a `main` package in
the module, built and run with `go run` from the Makefile, covered by the
normal `go test ./...` on every platform.

## D2. Generator CLI (`scripts/rsrc`)

```
rsrc -icons <dir> -format <syso|ico> [-arch amd64|arm64] [-version x.y.z…] -out <file>
```

- `-icons`: directory holding `civ-<N>.png`. Required sizes are exactly
  16, 20, 24, 32, 48, 64, 256; a missing size, a frame whose decoded
  dimensions disagree with its file name, or an undecodable PNG is an error.
- `-format ico`: writes a standalone `.ico` (used for `civ.ico` / NSIS).
  `-arch` / `-version` are rejected (usage error) so an ICO can never carry
  metadata by accident.
- `-format syso`: writes the COFF object; `-arch` and `-version` required.
- All output is built in memory and written only on success, so a failed
  run never leaves a partial file. Usage errors exit 2, failures exit 1,
  messages go to stderr prefixed `rsrc:`, nothing is printed on success.

Internals: one `resource set` builder produces the image payloads and the
`.rsrc` byte tree; the ICO writer and the COFF writer are two thin
serializers over the same payloads (the `.ico` entry mirrors
`GRPICONDIRENTRY` with an offset instead of an id).

## D3. Version handling

`parseVersion(s)` -> numeric `(major, minor, patch)` + prerelease flag.

| VERSION (from `git describe`) | FILEVERSION | Flags |
|---|---|---|
| `0.8.0` | 0,8,0,0 | 0 |
| `0.8.0-rc.1` | 0,8,0,0 | VS_FF_PRERELEASE |
| `0.7.0-3-gabc1234`, `0.8.0-dirty` | 0,7,0,0 / 0,8,0,0 | VS_FF_PRERELEASE |
| bare sha (`f1c3d7e`, shallow CI checkout) | 0,0,0,0 | VS_FF_PRERELEASE |
| anything else / empty | 0,0,0,0 | VS_FF_PRERELEASE |

The string fields FileVersion / ProductVersion always carry VERSION verbatim.
A numeric component above 65535 is a hard error (cannot be represented)
rather than silently wrong metadata. The VERSIONINFO block is ASCII-only,
en-US (0x0409), code page 1200.

## D4. Build integration (Makefile)

Windows targets only (`GOOS=windows`): the `build` / `build-dist` recipes

1. `env -u GOOS -u GOARCH go run ./scripts/rsrc -icons assets/icon/png
   -format syso -arch $(GOARCH) -version $(VERSION) -out rsrc_windows_$(GOARCH).syso`
2. `go build …` (the go tool links the object automatically)
3. `rm -f rsrc_windows_$(GOARCH).syso` -- also on failure, preserving the
   exit status, so an interrupted build cannot leave a stale object for the
   next plain `go build .`.

`env -u` is mandatory: command-line `GOARCH=arm64` is exported to recipes
and would cross-compile the generator itself. Non-Windows recipes are
untouched, and the `_windows_<arch>` filename suffix means an object can
never leak into a unix link even if one survived.

New maintainer target `icon`: re-renders the frames (`npm ci` under
`scripts/icon`, then `render.mjs`) and regenerates `civ.ico` through the
generator. It needs Node; the build itself never does.

Why generate instead of committing the `.syso`: the fixed-file version and
the prerelease flag depend on the build VERSION, which only exists at build
time (same reason the version is injected with `-ldflags`). A committed
object would drift from `civ version` output.

## D5. Determinism

- COFF `TimeDateStamp` = 0, resource directory `TimeStamp` = 0, fixed entry
  order (types 3 < 14 < 16; icon
  ids by ascending size). Nothing is read from the clock, the file system
  (mtimes), or the host OS.
- The only inputs are the committed PNG bytes and the two CLI strings
  (`VERSION`, `arch`), so `make build-dist VERSION=X GOOS=windows` yields
  the same `civ.exe` on windows-latest (build) and ubuntu-latest
  (verify-repro) exactly as today.

## D6. NSIS

`!define MUI_ICON "..\assets\icon\civ.ico"` and `!define MUI_UNICON` with
the same file. No `VI*` directives on the setup exe: VERSION can be
non-numeric in dev builds and `VIProductVersion` needs `x.x.x.x`. The
installer's `DisplayIcon` registry value already points at `civ.exe`, so
Add/Remove Programs follows the exe automatically.

## D7. CI guard

`unit-test` job (windows-latest) gets one step after `go build`:
`make build`, then PowerShell asserts `(Get-Item dist\amd64\civ.exe).VersionInfo`
has the expected FileDescription and that
`[System.Drawing.Icon]::ExtractAssociatedIcon` returns a non-null icon.
The release workflow needs no change (`build-windows` already uses `make
build-dist`; `verify-repro` proves the Linux rebuild still matches).

## D8. Trade-offs and alternatives

- **Commit the `.syso`** -- rejected: stale version metadata (D4).
- **`goversioninfo` / `akavel/rsrc`** -- rejected: external tool or Go
  dependency; breaks the zero-dependency and "same toolchain" story.
- **PNG frames for every size** -- would shrink the exe further but DIB is
  the safest format for the small sizes older shell paths still request.
- **Single artwork for all sizes** -- rejected after visual review at 16px
  (see research/icon-design.md).

## D9. Rollback

Reverting the change is one commit: remove `scripts/rsrc`, `scripts/icon`,
`assets/`, the Makefile block, the two NSIS defines and the CI step. There
is no data migration and no change to user-visible CLI behavior.
