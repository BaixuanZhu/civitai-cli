# Independent unix packaging layer and release matrix

## Goal

Build the decoupled packaging layer for macOS/Linux: generalized
Makefile/zip targets producing the four unix archives, a POSIX `install.sh`
one-liner with checksum verification, a restructured release pipeline that
publishes and attests every platform from one tag, and the documentation
(README + distribution playbook) that captures the multi-OS distribution
experience.

## User Value

macOS/Linux users get a trustworthy one-line install and portable zips from
the same release as Windows; the project gets a packaging layer that can
gain platforms without touching business code — the user's explicit
architectural requirement.

## Confirmed Facts

- Parent design (`../12-04-cross-platform-distribution/design.md`) fixes
  the layering contract: packaging lives in Makefile/scripts/installers/
  workflows/docs; the only seam is
  `civitai-cli-{goos}-{goarch}.zip` (single `civ` binary) + checksums.txt
  + the v* tag.
- `scripts/zipfile` (70 lines) is deterministic and already parameterized
  (`-out`, `-epoch`, input); reusable for unix unchanged.
- Makefile:18-23 already parameterizes GOOS/GOARCH; hardcodes `.exe` in
  `TARGET` (:23) and `-windows-` in the zip name (:100). Windows paths
  (`dist/<arch>/civ.exe`) must stay byte-stable for NSIS/verify-repro.
- release.yml today: one windows-latest job doing build+test+NSIS+zip+
  checksum+attest+release with explicit file lists, plus an ubuntu
  verify-repro job. Restructuring into build-windows / build-unix /
  publish / verify-repro / install-upgrade-smoke jobs is designed in the
  parent design.md.
- `install.ps1` (244 lines) is the behavioral blueprint: ASCII/BOM-less,
  `CIV_INSTALLER_MIRROR` prefix override, checksums.txt matched by bare
  file name, per-user install, proxy-native.
- macOS: `sha256sum` does not exist by default (`shasum -a 256` does);
  `unzip` exists; curl-downloaded binaries carry no quarantine xattr.
- Minimal linux images may lack `unzip`; `python3 -m zipfile` is the
  documented fallback.
- Sibling child 1 makes the code compile for unix and fixes the upgrade
  executable-name/mode gates. This child's Makefile and pipeline work can
  proceed in parallel because the contract is the file layout and names.
  The install.sh harness uses fake `civ` shell fixtures rather than unix Go
  builds; real `make zip` and published-asset verification happen after
  merge.

## Requirements

- **C2-R1 — Makefile generalization:** `BIN_EXT` per GOOS; unix output to
  `dist/<goos>-<goarch>/civ`; `zip` target emits
  `$(PRODUCT)-$(GOOS)-$(GOARCH).zip` (Windows name byte-identical to
  today); a `zips-unix` convenience target; `build-dist` works for all
  six targets. Windows targets/paths unchanged.
- **C2-R2 — install.sh:** POSIX sh, ASCII-only, `set -eu`, curl|sh-safe;
  `uname`-based platform/arch detection with clear unsupported-platform
  errors; `CIV_VERSION` pin or latest-release default;
  `CIV_INSTALLER_MIRROR` with install.ps1 semantics; checksum
  verification (`sha256sum` or `shasum -a 256`, fail closed);
  unzip → python3 fallback; installs mode-0755 `civ` into
  `${CIV_INSTALL_DIR:-$HOME/.local/bin}`; per-shell PATH guidance when
  needed (never edits profiles); ends by running `civ version`.
- **C2-R3 — hermetic install.sh harness:** a script-level test (runnable
  in CI without network) that builds fake release zips from temporary `civ`
  shell fixtures via `scripts/zipfile`, serves them through
  `CIV_INSTALLER_MIRROR`, and asserts happy-path install, tampered-checksum
  refusal, unsupported-platform error, and PATH-guidance output. It must not
  depend on `make zips-unix` or sibling-owned business-code compilation.
  Plus `sh -n`/`dash -n`/shellcheck cleanliness. The parent wires the script
  into the unix CI matrix after merge.
- **C2-R4 — release.yml restructure:** `build-windows` (existing steps
  minus checksum/attest/release) and `build-unix` (ubuntu-latest,
  goos × goarch matrix → four zips) upload workflow artifacts; new
  `publish` job (needs both) produces one checksums.txt over all eight binary
  assets, attests those six zips plus both setup exes, and creates the release
  with the full asset list + install.sh; `verify-repro` (needs publish)
  rebuilds all six zips on
  ubuntu and compares every hash with a per-target summary table. A new
  `install-upgrade-smoke` ubuntu/macOS matrix installs the published tag and
  upgrades a disposable same-source `VERSION=0.0.0` binary to it through the
  real GitHub release flow. Hyphenated tags (e.g. the `v0.0.1-rc.1` rehearsal)
  publish as GitHub prereleases so `/releases/latest` keeps naming the last
  stable; the smoke's upgrade leg opts discovery into prereleases via
  `CIV_UPGRADE_PRERELEASE=1`. Release-notes awk extraction is unchanged.
- **C2-R5 — docs:** README Install gains the macOS/Linux one-liner and
  manual-zip option with `chmod +x civ` and the Gatekeeper note; the platform
  statement and badge reflect windows+macos+linux; new
  `docs/distribution-playbook.md` (layering, contract, add-a-platform
  checklist, integrity story, rehearsal and old→latest upgrade-smoke
  procedure). CHANGELOG belongs to the parent.

## Acceptance Criteria

- [ ] **C2-AC1 (R1):** `make build-dist` + `make zip` produce correct
  artifacts for all six targets; the Windows zip name and
  `dist/<arch>/civ.exe` layout are byte-identical to v0.7.0 behavior.
- [ ] **C2-AC2 (R2, R3):** the hermetic harness uses fake `civ` fixtures with
  no business-tree build dependency and passes locally where supported;
  after parent integration it runs and passes in both unix CI legs. Coverage:
  happy path, tampered checksum (fails closed, non-zero exit, nothing
  installed), unsupported platform, and PATH guidance; `sh -n`, `dash -n`,
  and shellcheck are clean.
- [ ] **C2-AC3 (R4):** the restructured workflow passes yaml review and
  a rehearsal tag (`v0.0.1-rc.1`, parent-gated, published as a GitHub
  prerelease via the hyphen rule) publishes six zips + two
  setup exes + checksums.txt + install.ps1 + install.sh with attestations; verify-repro
  reports match on all six zip targets; both unix smoke legs install the
  published tag and upgrade a disposable `0.0.0` binary to it, ending with a
  runnable replacement that reports the rehearsal version.
- [ ] **C2-AC4 (R5):** README and the playbook are accurate against the
  shipped workflow (a reader can add a platform without reading workflow
  source); the playbook names the portability-gate pattern for new OS
  families.
- [ ] **C2-AC5:** zero packaging logic added to `internal/` by this
  child (it touches none of it); the zip contract remains the only seam.

## Out of Scope

- Portability gates, ci.yml, unix test fixes (child 1); CHANGELOG and
  release execution (parent).
- tar.gz or any second format; Homebrew/deb/rpm (parent D-1/D-2).
- Code signing/notarization (parent D-4).
