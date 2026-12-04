# Technical Design — cross-platform distribution

## Layering (the decoupling contract, user-mandated)

```
packaging layer (never imports business logic)
  Makefile packaging targets   scripts/zipfile   install.sh / install.ps1
  installer/ (NSIS)            .github/workflows/{ci,release}.yml
        |  produces and consumes files + names only
        v
contract (the single seam)
  civitai-cli-{goos}-{goarch}.zip = one archive holding one `civ` binary
                                    (civ.exe on Windows)
  checksums.txt                   = GNU sha256sum manifest over 6 zips + 2 setup exes
  release tag v*                  = the only version source
        ^                          |
        | consumes via runtime.GOOS/GOARCH only
business code (internal/)
  upgrade.expectedAssetName + exe name/mode pair   env stubs   longpath pair
  bootstrap GOOS gate
```

Rules:

- `internal/` never learns about channels, mirrors, scripts, or release
  layout. Its only distribution knowledge stays the pre-existing upgrade
  conventions: release asset name, checksums.txt, and the archive entry name
  (`civ.exe` / `civ`, now platform-gated). No channel or workflow knowledge
  is added.
- The packaging layer never imports Go business logic; it composes make
  targets and workflow steps.
- Adding a future platform = one matrix entry (+ one `_other`-style stub
  pair only if it is a new OS family). The playbook documents exactly this.

## Business-side portability (child 1: unix-portability-ci-guard)

- **env:** `path_other.go` (`//go:build !windows`) — no-op `Persist`,
  `EnsureUserPath`, `RemoveUserPath` with doc comments stating PATH setup
  belongs to the installer/shell profile off Windows.
- **longpath:** move `longPathName` (and the `syscall` import) from
  `bootstrap.go` into `longpath_windows.go`; `longpath_other.go` returns ""
  (POSIX has no 8.3 aliases).
- **bootstrap GOOS gate:** a per-platform const (`bootstrapSupported`:
  true on Windows, false elsewhere, living in the longpath file pair or its
  own pair) short-circuits `BootstrapEnabled()` to false off Windows. The
  volatile-dir guard, `normalizePath`'s `\` semantics, and `CIV_NO_BOOTSTRAP`
  become Windows-only concerns by construction instead of by accident.
  `civ unbootstrap` off Windows prints a one-line "nothing to do on this
  platform" note (stderr) and exits 0.
- **upgrade on unix:** keep `expectedAssetName` and the zip format unchanged,
  but fix two runtime portability blockers found in plan review: the
  hardcoded `exeName = "civ.exe"` becomes a small `_windows/_other` file pair
  (`civ.exe` vs `civ`), and unix extraction applies mode `0755` before the
  rename (Windows keeps its current behavior). `scripts/zipfile` stays
  unchanged; consumers, not archive metadata, own executable permissions.
  Child 1 tests archive-entry selection, the executable bit, `replaceExeAt`,
  `.bak` rollback, and `CleanupStaleBak` in temp dirs on both unix runners.
  A small opt-in discovery switch (`CIV_UPGRADE_PRERELEASE`, post-merge
  revision 2026-12-04) lets the release smoke — and rc-channel users — see
  GitHub prereleases; the default resolution path is byte-unchanged.
  A real release smoke in child 2 then builds a disposable `VERSION=0.0.0`
  binary from the tagged source and runs its `civ upgrade` against the
  published rehearsal release, proving download → checksum → extract →
  executable swap without needing a previous unix release.
- **CI guard (ci.yml):** new `cross-build` job — matrix goos × goarch (6)
  on ubuntu-latest running `go build ./... && go vet ./...` with **both**
  GOOS and GOARCH supplied to each command (cross-compile, seconds per
  target); new `test-unix` job — matrix [ubuntu-latest, macos-latest]
  running `go test ./...`. Registry-gated tests stay on the existing isolated
  Windows path. The existing Windows CI job is unchanged. During parent
  integration, `test-unix` also runs child 2's hermetic install.sh harness.
- **Test portability fixes:** whatever the first unix `go test` run
  surfaces (path separators, TempDir assumptions). Every fix keeps Windows
  behavior pinned by the existing suite.

## Packaging layer (child 2: unix-packaging-release)

- **Makefile:** `BIN_EXT` (`.exe` on Windows, empty otherwise). Windows
  keeps today's exact paths (`dist/<arch>/civ.exe`) so NSIS/verify-repro
  stay stable; unix builds to `dist/<goos>-<goarch>/civ`. The `zip` target
  output becomes `$(PRODUCT)-$(GOOS)-$(GOARCH).zip` — byte-identical name
  for Windows by construction. A `zips-unix` convenience target builds the
  four unix archives.
- **scripts/zipfile:** unchanged (deterministic, already parameterized).
- **install.sh (new, POSIX sh, ASCII-only):**
  `set -eu`; `mktemp -d` + trap cleanup; `uname -s`/`uname -m` mapping
  (Linux|Darwin → linux|darwin, x86_64 → amd64, arm64|aarch64 → arm64,
  anything else dies with a clear error); version from `CIV_VERSION` or the
  latest-release redirect; `CIV_INSTALLER_MIRROR` with install.ps1
  semantics; curl `-fsSL` (native proxy env); checksum verification via
  `sha256sum -c` or `shasum -a 256 -c` (whichever exists), matched by bare
  file name, fail closed; extraction via `unzip` with a
  `python3 -m zipfile` fallback; install `civ` mode 0755 into
  `${CIV_INSTALL_DIR:-$HOME/.local/bin}`; prints per-shell PATH guidance
  when the prefix is not on PATH (never edits profiles); finishes by
  running `civ version`. Validated with `sh -n`, `dash -n`, and shellcheck,
  plus a hermetic harness that serves a fake release layout through
  `CIV_INSTALLER_MIRROR` (file:// or local HTTP) so CI needs no network.
- **release.yml restructure:** `build-windows` (today's steps minus
  checksum/attest/release) and `build-unix` (ubuntu-latest, goos × goarch
  matrix → four zips) both upload workflow artifacts; a new `publish` job
  (needs both) downloads everything, writes one checksums.txt over all
  assets, attests all eight binary assets (six zips + two setup exes), and
  creates the release with the full asset list + `install.sh`; `verify-repro`
  (needs publish) rebuilds all six
  zips on ubuntu and compares every hash with a per-target summary table.
- **published-asset smoke:** `install-upgrade-smoke` (needs publish) runs on
  ubuntu-latest and macos-latest. Each leg installs the current tag through
  the **published** install.sh into a scratch prefix and runs `civ version`.
  It then builds a disposable `VERSION=0.0.0` binary from the same tagged
  source, places it in a separate scratch directory, runs real `civ upgrade`
  against the published rehearsal release (discovery opted into prereleases
  via `CIV_UPGRADE_PRERELEASE=1`, since the rehearsal publishes as a GitHub
  prerelease), and asserts the replaced binary runs and reports the tag.
  This covers AC5/AC6 end-to-end without a previous unix
  release; the scratch binary is single-use and never touches a real HOME.
- **Docs:** README Install gains the macOS/Linux option (one-liner +
  manual zip with `chmod +x civ` + Gatekeeper note) and the platform
  statement/badge is updated; new `docs/distribution-playbook.md` captures
  the layering, the contract, the add-a-platform checklist, the integrity
  story, and the rehearsal/upgrade-smoke procedure — the 分发经验 deliverable.

## Rollout and rollback

- **Rehearsal (user-approved 2026-12-04, outward):** before the real
  release, push a `v0.0.1-rc.1` tag to exercise the restructured pipeline
  end-to-end. Hyphenated tags publish as GitHub PRERELEASES (the publish
  job's hyphen rule), so `/releases/latest` and the default install feeds
  keep naming the last stable — stable users and fresh installs never see
  the rehearsal, and no post-rehearsal cleanup is needed. Verify assets,
  checksums, attestations, reproducibility, and both unix install/upgrade
  smoke legs. The upgrade leg uses a disposable same-source `0.0.0` binary
  with `CIV_UPGRADE_PRERELEASE=1` (the opt-in prerelease discovery channel
  added for exactly this), so one rehearsal tag is sufficient. Proceed to
  the real tag (plain, no hyphen → full release) only after every leg is
  green.
- **Rollback:** workflow changes revert cleanly; portability gates are
  additive build-tag files; no user data is ever touched. Windows behavior
  is pinned by the unchanged existing suite and the windows/amd64 matrix
  leg.

## Trade-offs recorded

- zip everywhere instead of tar.gz: locked by `upgrade.expectedAssetName` +
  `archive/zip` (D-2); unix users can still `unzip` everywhere the tool
  targets, and install.sh carries a python3 fallback for minimal images.
- No package-manager channels (D-1): avoids tap/formula/nfpm maintenance;
  the zip+script contract leaves room to add them later without breaking
  anything.
- `~/.local/bin` default (D-3): no sudo, mirrors the per-user Windows
  story; users wanting /usr/local/bin pass CIV_INSTALL_DIR.
