#!/bin/sh
# civitai-cli one-line installer (POSIX sh; macOS and Linux).
#
# Downloads the Release's portable zip, verifies SHA256 against checksums.txt
# (fail closed), extracts civ into the install prefix, prints PATH guidance
# when needed, and finishes by running `civ version`. Behavior mirrors
# install.ps1 and internal/upgrade's conventions (checksums.txt matched by
# bare file name, GNU sha256sum manifest format).
#
# NOTE: keep this file ASCII-only and BOM-less. Under `curl | sh` the body is
# decoded by the host's locale, and non-ASCII bytes mojibake on zh-CN consoles
# (the same reason install.ps1 is ASCII-only).
#
# Usage:
#   One-line install (all defaults):
#     curl -fsSL https://raw.githubusercontent.com/BaixuanZhu/civitai-cli/main/install.sh | sh
#   Pin a version:
#     curl -fsSL https://raw.githubusercontent.com/BaixuanZhu/civitai-cli/main/install.sh | CIV_VERSION=0.7.0 sh
#   Custom install dir:
#     curl -fsSL https://raw.githubusercontent.com/BaixuanZhu/civitai-cli/main/install.sh | CIV_INSTALL_DIR="$HOME/bin" sh
#
# Environment variables:
#   CIV_VERSION            Release version to install (leading v optional);
#                          defaults to the latest release via GitHub's
#                          /releases/latest/download/ redirect.
#   CIV_INSTALL_DIR        Install prefix. Default: $HOME/.local/bin (per-user,
#                          no sudo, mirroring the per-user Windows story).
#   CIV_INSTALLER_MIRROR   Download URL prefix override, trailing slash
#                          optional -- same semantics as install.ps1: the
#                          mirror serves the release assets flat
#                          (<mirror>/civitai-cli-<os>-<arch>.zip and
#                          <mirror>/checksums.txt). CIV_VERSION does not
#                          change mirror URLs. Default: GitHub Release feed.
#   HTTPS_PROXY/HTTP_PROXY Honored natively by curl.
set -eu

fail() {
    echo "install.sh: error: $*" >&2
    exit 1
}

info() {
    echo "$*"
}

command -v curl >/dev/null 2>&1 || fail "curl is required but was not found on PATH."

# -----------------------------------------------------------------------------
# Working directory (cleaned up on any exit).
# -----------------------------------------------------------------------------
tmp=$(mktemp -d) || fail "mktemp -d failed."
trap 'rm -rf "$tmp"' EXIT

# -----------------------------------------------------------------------------
# 1. Platform detection. The values map to the release asset name
#    civitai-cli-<os>-<arch>.zip agreed with internal/upgrade.
# -----------------------------------------------------------------------------
os_raw=$(uname -s)
case "$os_raw" in
    Linux)  os=linux ;;
    Darwin) os=darwin ;;
    *) fail "unsupported OS: $os_raw (civitai-cli supports Linux and macOS; on Windows use install.ps1)." ;;
esac

arch_raw=$(uname -m)
case "$arch_raw" in
    x86_64)          arch=amd64 ;;
    arm64|aarch64)   arch=arm64 ;;
    *) fail "unsupported CPU architecture: $arch_raw (civitai-cli supports amd64 and arm64)." ;;
esac

# -----------------------------------------------------------------------------
# 2. Resolve the download source. A mirror replaces the whole feed prefix
#    (flat layout, exactly like install.ps1); otherwise GitHub serves either
#    the pinned tag or the latest-release redirect.
# -----------------------------------------------------------------------------
version=${CIV_VERSION:-}
version=${version#v}
if [ -n "${CIV_INSTALLER_MIRROR:-}" ]; then
    base=${CIV_INSTALLER_MIRROR%/}/
elif [ -n "$version" ]; then
    base="https://github.com/BaixuanZhu/civitai-cli/releases/download/v${version}/"
else
    base="https://github.com/BaixuanZhu/civitai-cli/releases/latest/download/"
fi

zip_name="civitai-cli-${os}-${arch}.zip"
zip_path="$tmp/$zip_name"
checksum_path="$tmp/checksums.txt"

info "==> civitai-cli installer"
info "Source: $base"
info "Arch:   $arch (OS: $os_raw)"

# -----------------------------------------------------------------------------
# 3. Download the zip and the checksum manifest.
# -----------------------------------------------------------------------------
info "Downloading $zip_name ..."
curl -fsSL "$base$zip_name" -o "$zip_path" || fail "download failed: $base$zip_name"
curl -fsSL "${base}checksums.txt" -o "$checksum_path" \
    || fail "download failed: ${base}checksums.txt (a release without checksums.txt cannot be verified; aborting)"

# -----------------------------------------------------------------------------
# 4. Verify SHA256, fail closed. The manifest line is matched by bare file
#    name (tolerating the binary-mode '*' prefix), then checked with whichever
#    sha256 tool the platform has (macOS ships shasum, not sha256sum).
# -----------------------------------------------------------------------------
grep -F "$zip_name" "$checksum_path" > "$tmp/expected.txt" \
    || fail "no entry for $zip_name in checksums.txt; refusing to install an unverifiable download."

if ! command -v sha256sum >/dev/null 2>&1 && ! command -v shasum >/dev/null 2>&1; then
    fail "neither sha256sum nor shasum found; cannot verify the download."
fi

# verify_manifest <file>: checks the manifest with the platform's sha256 tool
# (macOS ships shasum, not sha256sum). A function, not a command variable, so
# the two-word "shasum -a 256" form needs no unsafe word splitting.
verify_manifest() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum -c "$1"
    else
        shasum -a 256 -c "$1"
    fi
}

info "Verifying SHA256 ..."
( cd "$tmp" && verify_manifest expected.txt ) || fail "SHA256 verification failed; the download may be corrupted or tampered with. Aborting."
info "SHA256 verified"

# -----------------------------------------------------------------------------
# 5. Extract (unzip preferred; python3 is the fallback for minimal images).
# -----------------------------------------------------------------------------
mkdir -p "$tmp/extract"
if command -v unzip >/dev/null 2>&1; then
    unzip -o -q "$zip_path" -d "$tmp/extract" || fail "extraction failed (unzip)."
elif command -v python3 >/dev/null 2>&1; then
    python3 -m zipfile -e "$zip_path" "$tmp/extract" || fail "extraction failed (python3 -m zipfile)."
else
    fail "cannot extract the zip: install unzip or python3 and retry."
fi
[ -f "$tmp/extract/civ" ] || fail "civ not found inside $zip_name; the package is malformed."

# -----------------------------------------------------------------------------
# 6. Install mode-0755 into the prefix. The archive entry is deliberately 0644
#    (deterministic zip bytes), so the executable bit is applied here.
#    rm -f first: unlinking a running binary is legal on POSIX, while
#    truncating it in place would fail with ETXTBSY.
# -----------------------------------------------------------------------------
# HOME may be unset in stripped environments (cron, env -i); fail with
# guidance instead of a bare "parameter not set" from set -u.
if [ -n "${CIV_INSTALL_DIR:-}" ]; then
    prefix=$CIV_INSTALL_DIR
elif [ -n "${HOME:-}" ]; then
    prefix=$HOME/.local/bin
else
    fail "HOME is not set; pass CIV_INSTALL_DIR=<dir> to choose an install location."
fi
mkdir -p "$prefix" || fail "cannot create install dir: $prefix"
rm -f "$prefix/civ"
if command -v install >/dev/null 2>&1; then
    install -m 0755 "$tmp/extract/civ" "$prefix/civ" || fail "install failed: $prefix/civ"
else
    # Two separate guards, not cp && chmod || fail: shellcheck SC2015 — an
    # &&/|| chain is not if-then-else and misreads as one.
    cp "$tmp/extract/civ" "$prefix/civ" || fail "install failed: $prefix/civ"
    chmod 0755 "$prefix/civ" || fail "install failed: $prefix/civ"
fi
info "Installed: $prefix/civ"

# -----------------------------------------------------------------------------
# 7. PATH guidance (print only -- never edit shell profiles).
# -----------------------------------------------------------------------------
case ":$PATH:" in
    *":$prefix:"*) ;;
    *)
        # SHELL may be unset under `curl | sh`; the guidance degrades to the
        # generic ~/.profile line in that case.
        shell_name=${SHELL:-sh}
        shell_name=${shell_name##*/}
        info ""
        info "note: $prefix is not on your PATH."
        case "$shell_name" in
            fish)
                info "      add it with:  fish_add_path $prefix"
                ;;
            zsh)
                info "      add it with:  export PATH=\"$prefix:\$PATH\"   # in ~/.zshrc"
                ;;
            bash)
                info "      add it with:  export PATH=\"$prefix:\$PATH\"   # in ~/.bashrc"
                ;;
            *)
                info "      add it with:  export PATH=\"$prefix:\$PATH\"   # in ~/.profile"
                ;;
        esac
        ;;
esac

# -----------------------------------------------------------------------------
# 8. Done -- prove the installed binary runs.
# -----------------------------------------------------------------------------
info ""
"$prefix/civ" version || fail "the installed binary did not run; check that $prefix/civ matches this platform."
