#!/bin/sh
# Hermetic harness for install.sh (the macOS/Linux one-line installer).
#
# Builds a FAKE release -- a shell-script civ fixture that prints a known
# version, packaged by the existing scripts/zipfile helper -- and drives
# install.sh against it through CIV_INSTALLER_MIRROR. This deliberately never
# compiles internal/ or runs make zips-unix: the packaging-layer harness must
# not depend on business-code unix build gates (real `make zip` output is
# verified post-merge by the release pipeline's install-upgrade-smoke job).
#
# Assertions:
#   1. happy path: installs civ mode 0755 and `civ version` prints the
#      fixture version
#   2. tampered checksums.txt (2a: wrong hash; 2b: asset entry missing):
#      non-zero exit, nothing installed (fail closed)
#   3. unsupported uname (PATH shim reporting FreeBSD): clean error naming
#      the value, before any download
#   4. PATH guidance printed when the install prefix is not on PATH
#      (4b: negative control -- prefix on PATH prints no guidance)
#
# Guarantees: no network (file:// mirror, or a 127.0.0.1 http.server when
# file:// is unusable), no real HOME (scratch dirs + env -i), no writes
# outside a mktemp workdir. Missing tools degrade to "skip" lines, never
# false failures; the summary reports exactly what ran.
#
# Usage: sh scripts/test-install-sh.sh
set -u

pass_count=0
fail_count=0
skip_count=0
ok()   { pass_count=$((pass_count + 1)); echo "ok $pass_count - $1"; }
bad()  { fail_count=$((fail_count + 1)); echo "not ok - $1"; }
skip() { skip_count=$((skip_count + 1)); echo "skip - $1"; }

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo_root=$(CDPATH= cd -- "$script_dir/.." && pwd)
install_sh="$repo_root/install.sh"
[ -f "$install_sh" ] || { echo "FATAL: install.sh not found at $install_sh"; exit 1; }

work=$(mktemp -d) || { echo "FATAL: mktemp -d failed"; exit 1; }
server_pid=""
cleanup() {
    [ -n "$server_pid" ] && kill "$server_pid" 2>/dev/null
    # A just-killed http.server can hold the docroot briefly on Windows;
    # retry once so cleanup never leaves the workdir behind.
    rm -rf "$work" 2>/dev/null || { sleep 1; rm -rf "$work" 2>/dev/null || true; }
}
trap cleanup EXIT

# Windows runners need SYSTEMROOT for some native tools even under env -i.
env_keep=""
case $(uname -s) in
    MINGW*|MSYS*|CYGWIN*) [ -n "${SYSTEMROOT:-}" ] && env_keep="SYSTEMROOT=$SYSTEMROOT" ;;
esac

echo "# install.sh hermetic harness"

# -----------------------------------------------------------------------------
# Tool gates. go builds the fixture zip; a sha tool writes the manifest;
# curl fetches through the mirror. Missing any of these skips everything.
# -----------------------------------------------------------------------------
for tool in go curl; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        skip "harness requires $tool on PATH; all legs skipped"
        echo "# passed 0, failed 0, skipped $skip_count"
        exit 0
    fi
done
if ! command -v sha256sum >/dev/null 2>&1 && ! command -v shasum >/dev/null 2>&1; then
    skip "harness requires sha256sum or shasum; all legs skipped"
    echo "# passed 0, failed 0, skipped $skip_count"
    exit 0
fi
# install.sh extracts with unzip or python3; without either, download legs
# cannot pass and are reported as skips below.
extract_ok=1
if ! command -v unzip >/dev/null 2>&1 && ! command -v python3 >/dev/null 2>&1; then
    extract_ok=0
fi

# -----------------------------------------------------------------------------
# Controlled uname for the supported legs. install.sh's detection is exercised
# with the SAME values on every host (real values where supported, else
# linux/x86_64), so this harness runs unchanged on Linux, macOS, and Windows
# Git Bash; real-OS install coverage belongs to the release smoke job.
# -----------------------------------------------------------------------------
real_uname=$(command -v uname)
shim_os=Linux
shim_arch=x86_64
case $("$real_uname" -s) in
    Linux)  shim_os=Linux ;;
    Darwin) shim_os=Darwin ;;
esac
case $("$real_uname" -m) in
    x86_64|amd64)   shim_arch=x86_64 ;;
    arm64|aarch64)  shim_arch=arm64 ;;
esac
case "$shim_os" in
    Linux)  os=linux ;;
    Darwin) os=darwin ;;
esac
case "$shim_arch" in
    x86_64) arch=amd64 ;;
    arm64)  arch=arm64 ;;
esac
zip_name="civitai-cli-$os-$arch.zip"

shimdir="$work/shim"
mkdir -p "$shimdir"
cat > "$shimdir/uname" <<EOF
#!/bin/sh
# Harness shim: pins uname to the values install.sh is being tested against.
case "\$1" in
    -s) echo "$shim_os" ;;
    -m) echo "$shim_arch" ;;
    *)  exec "$real_uname" "\$@" ;;
esac
EOF
chmod 755 "$shimdir/uname"

# Leg PATHs: shim first, then only system dirs -- never the real user PATH,
# and never the install prefix (except the 4b negative control).
base_path="$shimdir:/usr/local/bin:/opt/homebrew/bin:/usr/bin:/bin"
[ -d /mingw64/bin ] && base_path="$base_path:/mingw64/bin"

# -----------------------------------------------------------------------------
# Fake release: one shell-script civ fixture zipped by scripts/zipfile, plus
# a GNU-format checksums.txt. Tampered/missing-entry variants live beside it
# under one docroot so a single server (or file:// base) serves all legs.
# -----------------------------------------------------------------------------
fixture="$work/src/civ"
mkdir -p "$work/src"
cat > "$fixture" <<'EOF'
#!/bin/sh
# Fake civ for the install.sh harness: prints a known version line so the
# harness can prove the installed binary actually ran.
echo "civ version 0.0.0-fixture (fake fixture)"
EOF
chmod 755 "$fixture"

www="$work/www"
release_dir="$www/release"
mkdir -p "$release_dir"
if ! ( cd "$repo_root" && go run ./scripts/zipfile -out "$release_dir/$zip_name" -epoch 946684800 "$fixture" ); then
    skip "could not build the fixture zip with scripts/zipfile; all legs skipped"
    echo "# passed 0, failed 0, skipped $skip_count"
    exit 0
fi
if command -v sha256sum >/dev/null 2>&1; then
    ( cd "$release_dir" && sha256sum "$zip_name" > checksums.txt )
else
    ( cd "$release_dir" && shasum -a 256 "$zip_name" > checksums.txt )
fi

zeros=0000000000000000000000000000000000000000000000000000000000000000
tampered_dir="$www/tampered"
missing_dir="$www/missing"
mkdir -p "$tampered_dir" "$missing_dir"
cp "$release_dir/$zip_name" "$tampered_dir/"
printf '%s  %s\n' "$zeros" "$zip_name" > "$tampered_dir/checksums.txt"
cp "$release_dir/$zip_name" "$missing_dir/"
printf '%s  %s\n' "$zeros" "civitai-cli-solaris-sparc.zip" > "$missing_dir/checksums.txt"

# -----------------------------------------------------------------------------
# Serve the docroot: file:// first (no server process at all), then a
# 127.0.0.1 python3 http.server when file:// is unusable (curl on some
# platforms refuses file:// URLs with drive letters or spaces).
# -----------------------------------------------------------------------------
base=""
candidate=""
case $(uname -s) in
    MINGW*|MSYS*|CYGWIN*)
        if command -v cygpath >/dev/null 2>&1; then
            candidate="file:///$(cygpath -m "$www")"
        fi
        ;;
    *)
        candidate="file://$www"
        ;;
esac
if [ -n "$candidate" ] && curl -fsSL "$candidate/release/checksums.txt" >/dev/null 2>&1; then
    base="$candidate"
fi
if [ -z "$base" ] && python3 -c 'pass' >/dev/null 2>&1; then
    port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()' 2>/dev/null || true)
    if [ -n "$port" ]; then
        ( cd "$www" && exec python3 -m http.server "$port" --bind 127.0.0.1 >/dev/null 2>&1 ) &
        server_pid=$!
        tries=0
        while [ "$tries" -lt 5 ]; do
            if curl -fsSL "http://127.0.0.1:$port/release/checksums.txt" >/dev/null 2>&1; then
                base="http://127.0.0.1:$port"
                break
            fi
            tries=$((tries + 1))
            sleep 1
        done
    fi
fi

# -----------------------------------------------------------------------------
# Leg 3 (unsupported uname) needs no mirror: install.sh must die at detection,
# before any download. Runs even when serving is unavailable.
# -----------------------------------------------------------------------------
badshim="$work/shim-bad"
mkdir -p "$badshim"
cat > "$badshim/uname" <<'EOF'
#!/bin/sh
# Reports an OS install.sh must reject, to prove the unsupported-platform
# error names the offending value.
case "$1" in
    -s) echo FreeBSD ;;
    -m) echo amd64 ;;
    *)  echo FreeBSD ;;
esac
EOF
chmod 755 "$badshim/uname"
bad_path="$badshim:/usr/local/bin:/opt/homebrew/bin:/usr/bin:/bin"
[ -d /mingw64/bin ] && bad_path="$bad_path:/mingw64/bin"

home3="$work/home3"
mkdir -p "$home3"
out3="$work/leg3.out"
rc=0
env -i $env_keep HOME="$home3" PATH="$bad_path" SHELL=/bin/sh sh "$install_sh" >"$out3" 2>&1 || rc=$?
if [ "$rc" -ne 0 ] && grep -q "FreeBSD" "$out3"; then
    ok "unsupported uname: clean error naming FreeBSD (exit $rc)"
else
    bad "unsupported uname: expected non-zero exit naming FreeBSD (rc=$rc)"
    sed 's/^/    /' "$out3"
fi
if [ ! -e "$home3/.local/bin/civ" ]; then
    ok "unsupported uname: nothing installed"
else
    bad "unsupported uname: civ unexpectedly installed"
fi

if [ -z "$base" ]; then
    skip "no usable mirror (file:// refused and python3 http.server unavailable); download legs skipped"
else
    if [ "$extract_ok" -eq 0 ]; then
        skip "neither unzip nor python3 on PATH; download legs skipped"
    else
        # ---- Leg 1: happy path ------------------------------------------
        home1="$work/home1"
        mkdir -p "$home1"
        prefix1="$home1/.local/bin"
        out1="$work/leg1.out"
        rc=0
        env -i $env_keep HOME="$home1" PATH="$base_path" SHELL=/bin/sh \
            CIV_INSTALLER_MIRROR="$base/release" sh "$install_sh" >"$out1" 2>&1 || rc=$?
        if [ "$rc" -eq 0 ]; then
            ok "happy path: install.sh exited 0"
        else
            bad "happy path: install.sh exited $rc"
            sed 's/^/    /' "$out1"
        fi
        if [ -f "$prefix1/civ" ] && [ -x "$prefix1/civ" ]; then
            ok "happy path: civ installed executable at \$HOME/.local/bin"
        else
            bad "happy path: civ missing or not executable at $prefix1/civ"
        fi
        if grep -q "0.0.0-fixture" "$out1"; then
            ok "happy path: installed civ ran and reported the fixture version"
        else
            bad "happy path: fixture version missing from output"
        fi

        # ---- Leg 2a: tampered checksum (wrong hash) ----------------------
        home2a="$work/home2a"
        mkdir -p "$home2a"
        out2a="$work/leg2a.out"
        rc=0
        env -i $env_keep HOME="$home2a" PATH="$base_path" SHELL=/bin/sh \
            CIV_INSTALLER_MIRROR="$base/tampered" sh "$install_sh" >"$out2a" 2>&1 || rc=$?
        if [ "$rc" -ne 0 ] && [ ! -e "$home2a/.local/bin/civ" ]; then
            ok "tampered checksum: non-zero exit (rc=$rc), nothing installed"
        else
            bad "tampered checksum: expected refusal (rc=$rc)"
            sed 's/^/    /' "$out2a"
        fi

        # ---- Leg 2b: checksums.txt lacks the asset entry -----------------
        home2b="$work/home2b"
        mkdir -p "$home2b"
        out2b="$work/leg2b.out"
        rc=0
        env -i $env_keep HOME="$home2b" PATH="$base_path" SHELL=/bin/sh \
            CIV_INSTALLER_MIRROR="$base/missing" sh "$install_sh" >"$out2b" 2>&1 || rc=$?
        if [ "$rc" -ne 0 ] && [ ! -e "$home2b/.local/bin/civ" ] && grep -q "no entry" "$out2b"; then
            ok "missing manifest entry: fail-closed with a clear error, nothing installed"
        else
            bad "missing manifest entry: expected fail-closed refusal (rc=$rc)"
            sed 's/^/    /' "$out2b"
        fi

        # ---- Leg 4: PATH guidance ----------------------------------------
        home4="$work/home4"
        custom4="$work/custom-prefix"
        mkdir -p "$home4"
        out4="$work/leg4.out"
        rc=0
        env -i $env_keep HOME="$home4" PATH="$base_path" SHELL=/bin/sh \
            CIV_INSTALL_DIR="$custom4" CIV_INSTALLER_MIRROR="$base/release" \
            sh "$install_sh" >"$out4" 2>&1 || rc=$?
        if [ "$rc" -eq 0 ] && grep -q "not on your PATH" "$out4" && grep -qF "$custom4" "$out4"; then
            ok "PATH guidance: printed with the install prefix when prefix not on PATH"
        else
            bad "PATH guidance: expected guidance naming $custom4 (rc=$rc)"
            sed 's/^/    /' "$out4"
        fi

        # ---- Leg 4b: negative control (prefix on PATH -> no guidance) ----
        home4b="$work/home4b"
        custom4b="$work/custom-prefix-onpath"
        mkdir -p "$home4b"
        out4b="$work/leg4b.out"
        rc=0
        env -i $env_keep HOME="$home4b" PATH="$base_path:$custom4b" SHELL=/bin/sh \
            CIV_INSTALL_DIR="$custom4b" CIV_INSTALLER_MIRROR="$base/release" \
            sh "$install_sh" >"$out4b" 2>&1 || rc=$?
        if [ "$rc" -eq 0 ] && ! grep -q "not on your PATH" "$out4b"; then
            ok "PATH guidance: suppressed when the prefix is already on PATH"
        else
            bad "PATH guidance: unexpectedly printed with prefix on PATH (rc=$rc)"
            sed 's/^/    /' "$out4b"
        fi
    fi
fi

echo "# passed $pass_count, failed $fail_count, skipped $skip_count"
[ "$fail_count" -eq 0 ]
