# Distribution playbook

How `civ` ships to users: the layering contract, the release pipeline, the
integrity story, and the procedures for adding a platform and rehearsing a
release. Read this before touching the Makefile packaging targets,
`install.sh` / `install.ps1`, the NSIS installer, or
`.github/workflows/release.yml`.

---

## 1. Layering (the decoupling contract)

Distribution is a **packaging layer** that never imports business logic. The
only seam between the two is a set of file names and formats — the *contract*.

```
packaging layer (never imports business logic)
  Makefile packaging targets   scripts/zipfile   install.sh / install.ps1
  installer/ (NSIS)            .github/workflows/{ci,release}.yml
        |  produces and consumes files + names only
        v
contract (the single seam)
  civitai-cli-{goos}-{goarch}.zip = one archive holding one `civ` binary
                                    (civ.exe on Windows, mode 0644 on purpose)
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
  layout. Its only distribution knowledge is the pre-existing upgrade
  convention: the release asset name, `checksums.txt`, and the archive entry
  name (`civ.exe` / `civ`). No channel or workflow knowledge may be added.
- The packaging layer never imports Go business logic; it composes make
  targets and workflow steps.
- The version flows one way: the `v*` tag → `-ldflags -X ...Version=` → the
  binary. No version literal is hardcoded anywhere in source.

### Where each piece lives

| Piece | File(s) | Role |
|---|---|---|
| Build/packaging targets | `Makefile` | `build-dist`, `zip`, `zips-unix`, `installer-only`; per-platform output dirs |
| Deterministic packager | `scripts/zipfile/main.go` | Byte-reproducible zip (all entry metadata pinned to `SOURCE_DATE_EPOCH`) |
| Resource packager | `scripts/rsrc/main.go` | Windows icon + `VERSIONINFO` → `.syso` / `.ico` from the committed frames in `assets/icon/png/` (fixed bytes; generated before `go build`, removed after) |
| App icon | `assets/icon/` | SVG sources, rendered PNG frames, `civ.ico` (NSIS); re-render with `make icon` |
| Unix installer | `install.sh` | POSIX sh one-liner: detect, download, verify (fail closed), install, PATH guidance |
| Windows installer | `install.ps1` | PowerShell one-liner with the same mirror/checksum semantics |
| NSIS wizard | `installer/civitai-cli.nsi` | Windows setup exe (per-user, no UAC) |
| Release pipeline | `.github/workflows/release.yml` | build-windows / build-unix / publish / verify-repro / install-upgrade-smoke |
| Installer harness | `scripts/test-install-sh.sh` | Hermetic install.sh test (fake release, no network, no real HOME) |

---

## 2. The contract in detail

- **Asset name:** `civitai-cli-{goos}-{goarch}.zip` where goos ∈
  {windows, linux, darwin} and goarch ∈ {amd64, arm64}.
  `internal/upgrade`'s `expectedAssetName()` derives the identical name from
  `runtime.GOOS`/`runtime.GOARCH`, and both installers construct it from
  `uname` / OS-arch detection. Renaming an asset breaks self-update.
- **Archive contents:** exactly one file at the zip root: `civ.exe` (Windows)
  or `civ` (unix). `civ upgrade` extracts by that entry name.
- **Entry mode 0644 is deliberate.** Deterministic bytes require pinned
  metadata, so the archive never carries the executable bit. Consumers own
  it: `install.sh` installs `-m 0755`, and `civ upgrade` chmods `0755` after
  extraction on unix. Manual unzip users run `chmod +x civ` (README Option 4).
- **`checksums.txt`:** GNU coreutils `sha256sum` format over all eight binary
  assets (six zips + two setup exes). Every consumer (`civ upgrade`,
  `install.ps1`, `install.sh`) matches lines by **bare file name** and
  tolerates the binary-mode `*` prefix, and every consumer **fails closed**
  when its asset has no entry.
- **Tag:** `v*` push triggers the pipeline; `${tag#v}` is the injected
  version; the CHANGELOG `## [x.y.z]` heading supplies the release notes.
  **Hyphen rule:** a tag with a semver prerelease suffix (`v0.0.1-rc.1`)
  publishes as a GitHub prerelease, so `/releases/latest` keeps naming the
  last stable; a plain tag publishes as a full release.

---

## 3. The release pipeline

`release.yml` runs five jobs on every `v*` tag:

```
build-windows (windows-latest)   test gate -> build-dist x2 -> NSIS x2 -> zip x2
build-unix (ubuntu-latest)       matrix goos x goarch -> build-dist + zip
        |                                 (linux/darwin x amd64/arm64)
        v
publish (ubuntu-latest)          download artifacts -> one checksums.txt over
                                 the 8 binaries -> attest the same 8 -> GitHub
                                 Release with 8 binaries + checksums.txt +
                                 install.ps1 + install.sh
        |
        v
verify-repro (ubuntu-latest)     rebuild all six zips from the tag, extract
                                 each published zip, compare every binary hash,
                                 per-target summary table
install-upgrade-smoke            matrix ubuntu-latest / macos-latest:
(ubuntu + macOS)                   1. install the tag via the PUBLISHED
                                   install.sh into a scratch prefix, run
                                   `civ version`
                                2. build a disposable VERSION=0.0.0 binary from
                                   the same tagged source, run real
                                   `civ upgrade` against the published release
                                   (prerelease-aware via
                                   CIV_UPGRADE_PRERELEASE=1), assert the
                                   replacement is executable and reports the
                                   tag
```

Permissions are least-privilege: the workflow default is `contents: read`;
only `publish` elevates (`contents: write` + `id-token: write` +
`attestations: write`); the verification jobs are explicitly read-only.

The unit-test gate runs once, in `build-windows` (the registry-gated tests
need the isolated Windows VM); `build-unix` compiles and packages only.

---

## 4. The integrity story

Four mechanisms stack; each covers a different threat:

1. **Reproducible builds.** Pinned toolchain (`go.mod` `go`/`toolchain`
   directives, CI reads `go-version-file`), `CGO_ENABLED=0 -trimpath
   -buildvcs=false`, version injected by ldflags, and `scripts/zipfile`
   pinning every zip entry field to `SOURCE_DATE_EPOCH`. On Windows the
   icon/version resource object comes from `scripts/rsrc`, which writes only
   fixed bytes derived from committed frames and the same `VERSION` — no
   clock, no host paths — so it adds nothing machine-specific. Same source +
   same toolchain = byte-identical artifacts on any machine. (`Compress-Archive`
   is forbidden: local-time timestamps break this. The NSIS setup exe is the
   one non-reproducible artifact — makensis embeds build metadata — and is
   covered by mechanisms 2–3 instead.)
2. **`checksums.txt`.** One manifest over all eight binaries, verified by
   `civ upgrade` and both installers before anything is executed or
   installed. Fail-closed: a missing manifest entry aborts the install.
3. **Keyless attestation.** Every binary asset carries a sigstore
   build-provenance attestation signed via the workflow's OIDC identity,
   proving which commit and workflow produced it. Verify any download:

   ```bash
   gh attestation verify --repo BaixuanZhu/civitai-cli <file>
   ```

4. **`verify-repro`.** After publish, an independent Linux job rebuilds all
   six zips from the tagged source and compares every extracted binary hash
   against the published assets. A mismatch fails the pipeline loudly.

The install-time smoke (job 5 in the diagram) is the end-to-end proof that
the published assets actually work on real macOS/Linux: install from the
published installer, then self-update through the real release flow.

---

## 5. Adding a platform

The contract makes this a packaging-layer change only. For a new target
within an existing OS family (e.g. `linux/armv7`) or a new OS:

1. **Makefile:** nothing to change for another `GOOS`/`GOARCH` pair —
   `BIN_EXT` and `DIST_DIR` already derive from them. (A non-`windows` GOOS
   automatically gets `dist/<goos>-<goarch>/civ`.)
2. **Portability gates (only for a new OS family):** business code compiles
   per-OS through small file pairs; add the stub half for the new family,
   imitating the existing pattern:
   - `internal/env/path_<os>.go` (`Persist` / `EnsureUserPath` /
     `RemoveUserPath`; no-op off Windows),
   - `internal/app/longpath_<os>.go` (`longPathName`; empty off Windows) and
     the `bootstrapSupported` const (false off Windows),
   - `internal/upgrade`'s exe-name/mode pair (`civ.exe` vs `civ`, chmod after
     extraction on unix-likes).
   This is the **portability-gate pattern**: a `_windows` / `_other` (or
   per-GOOS) file pair keeps OS specifics out of shared code. If the new OS
   is unix-like, the existing `_other` halves already cover it — verify with
   `GOOS=<new> GOARCH=<arch> go build ./... && go vet ./...`.
3. **CI:** add the target to the `cross-build` matrix in `ci.yml` (and to
   `test-unix` if it is a runnable unix), and to the `build-unix` matrix in
   `release.yml` (or a new build job if it needs a different runner).
4. **Release wiring:** add the new zip to `publish`'s checksums list, the
   attestation `subject-path`, the release `files` list, and the
   `verify-repro` rebuild/compare loops. If the platform is installable by
   `install.sh`, extend its `uname` mappings; if it is Windows-like, decide
   whether NSIS/install.ps1 apply.
5. **Docs:** update the README platform statement/badge and this playbook.

No `internal/` change beyond the stub pair is ever needed — that is the point
of the contract.

---

## 6. Rehearsing a release (rc procedure)

Run this before the first real release on a restructured pipeline, and after
any change to `release.yml`'s job graph:

1. **Tag `v0.0.1-rc.1`** and push it. The hyphen rule (section 2) publishes
   it as a GitHub **prerelease**, so `/releases/latest` and the default
   install feeds keep serving the last stable — stable installs and their
   `civ upgrade` never see the rehearsal, and no post-rehearsal cleanup is
   needed. The low version is a second belt: existing stable installs
   (>= v0.7.0) would compare it as *older* and skip the downgrade even if
   they saw it.
2. Watch the five jobs. `publish` must upload 8 binaries + `checksums.txt` +
   both installers; `verify-repro` must report `match` on all six targets;
   both `install-upgrade-smoke` legs must end green.
3. The upgrade leg needs no previous unix release: it builds a disposable
   `VERSION=0.0.0` binary from the same tagged source and runs its real
   `civ upgrade` against the rehearsal release — with
   `CIV_UPGRADE_PRERELEASE=1`, because prerelease discovery is opt-in —
   proving download → checksum → extract → executable swap → the
   replacement reports `0.0.1-rc.1`. The scratch binary is single-use and
   never touches a real HOME.
4. Verify attestations on a downloaded asset:
   `gh attestation verify --repo BaixuanZhu/civitai-cli <file>`.
5. Only then tag the real release with a **plain tag** (no hyphen suffix),
   which publishes as a full release and becomes the new
   `/releases/latest`. Rollback is trivial at every step: the pipeline is
   packaging-layer only, and deleting the rehearsal release + tag restores
   the prior state.

The CHANGELOG entry for the real version must exist before tagging (the
release-notes awk extracts the `## [x.y.z]` section); the rehearsal tag
needs no CHANGELOG section — the pipeline falls back to generated notes.
