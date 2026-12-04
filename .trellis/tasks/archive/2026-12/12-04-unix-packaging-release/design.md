# Technical Design — unix packaging layer and release matrix

## Makefile

- `BIN_EXT := $(if $(filter windows,$(GOOS)),.exe,)`; Windows keeps
  `TARGET := $(DIST)/$(GOARCH)/$(BINARY).exe` (byte-stable layout for
  NSIS and verify-repro); unix uses
  `TARGET := $(DIST)/$(GOOS)-$(GOARCH)/$(BINARY)`.
- `zip` target output: `$(DIST)/$(PRODUCT)-$(GOOS)-$(GOARCH).zip`
  (resolves to today's exact name on Windows).
- New `zips-unix`: loops GOOS ∈ {linux, darwin} × GOARCH ∈ {amd64, arm64}
  calling `build-dist` + `zip` per target (each in its own dist dir, so
  no clobbering).
- `installer-only` and NSIS flow stay Windows-only and untouched.

## install.sh (new, repo root, next to install.ps1)

Structure (~150 lines POSIX sh, ASCII-only):

1. Header comment: usage (`curl -fsSL <raw-url>/install.sh | sh`),
   env vars (`CIV_VERSION`, `CIV_INSTALL_DIR`, `CIV_INSTALLER_MIRROR`,
   `HTTPS_PROXY`/`HTTP_PROXY` honored by curl natively), same mirror
   semantics as install.ps1 (prefix, trailing slash optional).
2. `set -eu`; `TMP=$(mktemp -d)`; `trap 'rm -rf "$TMP"' EXIT`.
3. Detect: `uname -s` → linux|darwin (else die naming the value);
   `uname -m` → amd64|arm64 (x86_64, arm64|aarch64; else die).
4. Resolve version: `CIV_VERSION` or `latest` (mirror base +
   `latest/download` path, exactly like install.ps1's feed handling).
5. Download `civitai-cli-<os>-<arch>.zip` + `checksums.txt` via
   `curl -fsSL` into TMP.
6. Verify: prefer `sha256sum -c`, else `shasum -a 256 -c`; extract the
   one matching line by bare file name (grep -F), fail closed with a
   clear message when the asset is absent from the manifest.
7. Extract: `unzip -o -q` if present, else `python3 -m zipfile -e`,
   else die with guidance.
8. Install: `mkdir -p "$PREFIX"`; `install -m 0755` (or cp+chmod
   fallback) the binary as `civ`; `PREFIX=${CIV_INSTALL_DIR:-$HOME/.local/bin}`.
9. PATH guidance: if `command -v civ` fails after install, print the
   exact `export PATH=...` line for the detected `$SHELL` profile —
   print only, never edit profiles.
10. Run `"$PREFIX/civ" version` and echo the result.

Validation: `sh -n`, `dash -n` (when available), shellcheck (CI),
ASCII-only grep, and the hermetic harness below.

## Hermetic harness (scripts/test-install-sh.sh)

Create a fake release from a temporary `civ` shell script that prints a known
version, package it with the existing `scripts/zipfile` helper, and generate
`checksums.txt`. This deliberately does **not** use `make zips-unix` or compile
`internal/`, so child 2 can complete its harness independently of child 1.
Serve the layout via `CIV_INSTALLER_MIRROR=file://...` (or a
`python3 -m http.server` on localhost when file:// is insufficient), then run
install.sh under `env -i` with a scratch HOME and assert: happy path installs
and `civ version` runs; a tampered manifest exits non-zero and installs
nothing; an unsupported `uname` (mocked via a PATH shim) errors cleanly; PATH
guidance appears when the prefix is absent from PATH. No network or real HOME.

Child 2 runs the harness locally where the host supports it. The parent wires
`sh scripts/test-install-sh.sh` into the unix CI matrix after both children
merge (post-merge ci.yml integration), so the test has an explicit owner and
cannot become an orphaned local-only script.

## release.yml restructure

```
build-windows (windows-latest)  : test gate + build-dist x2 + NSIS x2
                                  + zip x2  -> upload-artifact "win"
build-unix (ubuntu-latest)      : matrix goos x goarch -> build-dist + zip
                                  -> upload-artifact "unix-<os>-<arch>"
publish (needs: both)           : download artifacts -> sha256sum over all
                                  8 binary assets -> attest all 8 binaries
                                  -> softprops release (11 assets: 8 binaries
                                  + checksums.txt + install.ps1 + install.sh;
                                  prerelease when the tag has a hyphen suffix)
                                  -> CHANGELOG awk notes (unchanged)
verify-repro (needs: publish)   : rebuild all six zips on ubuntu ->
                                  compare every hash -> summary table
install-upgrade-smoke           : matrix ubuntu-latest / macos-latest
  (needs: publish)                install published tag via published install.sh
                                  -> scratch civ version
                                  build same source with VERSION=0.0.0
                                  -> real civ upgrade to the rehearsal prerelease
                                  (CIV_UPGRADE_PRERELEASE=1)
                                  -> replaced civ is executable and reports tag
```

The smoke uses isolated HOME/install/temp directories and treats the upgraded
binary as single-use. Before invoking `civ upgrade`, poll the tag's release
endpoint (`/releases/tags/<tag>`) with a bounded timeout until it exists, so
normal GitHub propagation delay does not become a flaky failure. The
rehearsal publishes as a GitHub PRERELEASE (the publish job marks any
hyphenated tag), so `/releases/latest` and the default install feeds keep
naming the last stable — no post-rehearsal cleanup, and stable users never
see the rc. The upgrade leg therefore opts discovery into prereleases with
`CIV_UPGRADE_PRERELEASE=1`; the fake old binary is `0.0.0`, which compares
older than `0.0.1-rc.1`. No second rehearsal tag is needed.

The unit-test gate stays in build-windows (single source of test truth
pre-publish); build-unix compiles only. Job permissions: publish keeps
`contents: write` + `id-token: write` + `attestations: write`; the build
jobs need none of them, and verify-repro/install-upgrade-smoke are read-only
(least privilege improvement over today).

## Docs

- README: new "macOS / Linux" install option (`curl -fsSL
  https://raw.githubusercontent.com/BaixuanZhu/civitai-cli/main/install.sh | sh`),
  manual zip instructions including `chmod +x civ` (deterministic zip entries
  intentionally stay `0644`), Gatekeeper note (curl installs carry no
  quarantine; browser downloads may need `xattr -d com.apple.quarantine`),
  platform statement/badge updated to Windows + macOS + Linux.
- `docs/distribution-playbook.md`: the layering diagram, the zip
  contract, the add-a-platform checklist (matrix entry + optional
  `_other` stub pair + playbook update), the integrity story
  (reproducible builds + checksums + attestation + verify-repro), and
  the rc-rehearsal procedure.

## Rollback

All changes live in the packaging layer; reverting restores the v0.7.0
pipeline. The rehearsal tag validates the restructure before any real
release depends on it.
