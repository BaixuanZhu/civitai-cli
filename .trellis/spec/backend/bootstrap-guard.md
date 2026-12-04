# Bootstrap Guard Guidelines

> The volatile-location guard behind the startup bootstrap in
> `internal/app/bootstrap.go`, which decides whether the exe directory may be
> registered into the user PATH. Established by task
> `12-03-bootstrap-volatile-guard` (2026-12-03), ported from the jvm
> `e76de34` fix.

---

## Scenario: a volatile exe must never write the user PATH

### 1. Scope / Trigger

This project has exactly **one** entry point that writes a user-persistent
path: `main.go` startup maintenance → `app.BootstrapEnabled()` →
`env.EnsureUserPath()` (HKCU\Environment\PATH, idempotent append). The
reverse hook `civ unbootstrap` only removes. There is no shell-profile write
side (completion only prints scripts; skill writes home files that contain no
exe path; upgrade touches only the exe's own directory), and no
doctor/init-style bypass.

Any **future** entry point that writes the exe path into a user-persistent
location must reuse the same position check (`exeInVolatileDir` over
`currentVolatileDirs()`). It is currently package-private because no second
caller exists (YAGNI); when a second write entry appears, export it then —
do not re-implement the path math.

### 2. Signatures

```go
// internal/app/bootstrap.go
var Bootstrap = "on" // ldflags-injected; make build injects off

func BootstrapEnabled() bool                                       // main's startup gate
func BootstrapSupported() bool                                     // platform gate: true only on Windows
func bootstrapEnabled(exe, noBootEnv string, dirs []string) bool   // pure
func currentExe() string                                           // "" on lookup failure
func currentVolatileDirs() []string                                // the only env-reading site
func volatileDirs(tempDir, goTmpDir, goCache, userCacheDir string) []string
func goEnvFile() string
func goEnvFileDirs(file string) (goCache, goTmpDir string)
func exeInVolatileDir(exe string, dirs []string) bool              // package-private
func isUnderDir(exe, dir string) bool

// internal/app/longpath_windows.go / longpath_other.go (//go:build pair)
const bootstrapSupported = true  // false in longpath_other.go; short-circuits BootstrapEnabled off Windows
func longPathName(p string) string  // GetLongPathName on Windows; "" stub elsewhere
```

### 3. Contracts

**Volatile root set** (`volatileDirs` returns a fixed order; duplicates
allowed):

1. `os.TempDir()`
2. `GOTMPDIR` (env var or go env file)
3. `GOCACHE` (env var or go env file; `off`, case-insensitive, is skipped)
4. `{os.UserCacheDir()}\go-build` (default build cache root; added
   unconditionally whenever UserCacheDir is available)

Collection rules: TrimSpace, empty values skipped, relative paths expanded
with `filepath.Abs` (skipped on failure), UserCacheDir/UserConfigDir lookup
failure skips only the corresponding root.

**Value precedence** (mirrors Go's `cfg.Getenv`): non-empty env var > go env
file > default. Inside a `go run` child process the `GOCACHE` env var is
empty even when the exe runs from the build cache, so reading only the
environment misjudges; the default root must be reconstructed.

**go env file**: `GOENV` when non-empty and not `off`, otherwise
`{os.UserConfigDir()}\go\env` (Windows: `%AppData%\go\env` — distinct from
UserCacheDir's `%LocalAppData%`). Format: `KEY=VALUE` lines whose key starts
with `A-Z` (comments, blank lines, malformed lines, and lowercase keys are
ignored); the last repeated key wins; values are verbatim (no quote or
variable expansion); a trailing `\r` is stripped. A missing/unreadable file
yields empty results. `GOROOT/go.env` is out of scope.

**Path comparison**: best-effort 8.3 short-name expansion
(`GetLongPathName`) + `filepath.Clean` + lowercase on both sides, then
`e == d || HasPrefix(e, d+"\\")` so a sibling like `go-build2` is not a
false positive.

**Decision order** (`bootstrapEnabled`): `CIV_NO_BOOTSTRAP` non-blank → off;
`Bootstrap == "off"` (ldflags) → off; exe empty → on (lookup failure never
blocks); exe under any volatile root → off; otherwise on.

**Switch/position separation**: `exeInVolatileDir` looks at the location
only, never at `CIV_NO_BOOTSTRAP` / `Bootstrap=off`. `bootstrapEnabled`
composes the env/ldflags switches on top. Keeping the layers separate means
a future explicit write entry (a doctor/init analog) can reuse the position
check without inheriting the automatic switches.

### 4. Validation & Error Matrix

| Condition | Behavior |
|---|---|
| `CIV_NO_BOOTSTRAP` non-blank after TrimSpace | no bootstrap (any build, any location) |
| `Bootstrap == "off"` (ldflags) | no bootstrap |
| exe empty (`os.Executable` failed) | `bootstrapEnabled` returns true (never blocks); `exeInVolatileDir` returns false |
| exe under a volatile root | no bootstrap |
| `GOCACHE=off` (any case) | not added as a root |
| empty `GOTMPDIR` / `GOCACHE` | skipped |
| `os.UserCacheDir` / `os.UserConfigDir` failure | corresponding root skipped, no panic |
| `GOENV=off` | go env file not read |
| go env file missing/unreadable | skipped, no error |
| relative root path | expanded via `filepath.Abs`; skipped on failure |
| exe path does not exist | `normalizePath` falls back to Clean+lowercase (may misjudge — known boundary) |

### 5. Good / Base / Bad Cases

- **Good**: an installer/zip install under Program Files or the user
  directory → first run bootstraps, PATH points at a stable directory.
- **Base**: `go build` output in the repo or any user-chosen directory →
  still bootstraps (deliberate); `make build` (Bootstrap=off) → never
  auto-bootstraps; `go install` output in `GOPATH\bin` → bootstraps
  (non-volatile).
- **Bad (all must be blocked)**:
  - `go run` cold cache: `{Temp}\go-build<N>\b001\exe\civ.exe`
  - `go run` hot cache: `{UserCacheDir}\go-build\<2hex>\<64hex>-d\civ.exe`
  - hot cache after `go env -w GOCACHE=D:\cache`: `D:\cache\<2hex>\<hash>-d\civ.exe`
  - cold cache under a custom `GOTMPDIR`
  - an exe unpacked/copied anywhere under the system Temp

### 6. Tests Required

Unit (pure/table-driven, zero registry contact, run locally). The four
Windows-path-semantics tables live in `internal/app/bootstrap_windows_test.go`
(`//go:build windows`): `isUnderDir`'s `\` containment and `filepath.IsAbs`
semantics only execute on Windows (production short-circuits via
`bootstrapSupported` elsewhere), so the tables pin Windows behavior there;
everything platform-neutral stays in `bootstrap_test.go`:

- `TestIsUnderDir_Behavior` (windows-tagged): case, both slash directions, trailing
  separator, the `Temp2` prefix trap (8.3 short/long-name expansion is
  `normalizePath`'s pre-existing job and is not re-tested here).
- `TestExeInVolatileDir_Behavior` (windows-tagged): hot-cache default root, custom GOCACHE,
  GOTMPDIR, install dir, `go\bin`, empty exe.
- `TestBootstrapEnabled_Behavior` (windows-tagged): the three switch layers × hot/cold/
  custom/persisted location scenarios, decision-order regression, the
  `go-build2` prefix trap.
- `TestVolatileDirs_Behavior` (windows-tagged): order, `off`, empty values, empty
  UserCacheDir, relative-path expansion.
- `TestGoEnvFileDirs_Behavior`: repeated keys, CRLF, comments/malformed/
  lowercase keys, verbatim values, missing file, `off`.
- `TestCurrentVolatileDirs_Behavior`: env overrides file values,
  `GOENV=off`.
- `TestBootstrapSupported_MatchesPlatform`: the compile-time const pair is
  true exactly on Windows (runs on every host).
- `longpath_other_test.go` (`!windows`-tagged): `BootstrapEnabled()` is
  false by construction off Windows; the `longPathName` stub returns "".

Integration (`scripts/integration-test.sh`, **gated on
`CIV_TEST_REGISTRY=1`** plus `command -v go`; placed before the self-update
section, which may replace `$EXE`):

- G1: `CIV_NO_BOOTSTRAP=` (cleared) `go run . version` ×2 — cold then hot
  cache → registry user PATH must not contain `go-build`.
- G2: `GOENV` pointing at a scratch go env file with `GOCACHE=<scratch>`,
  `go run` ×2 → PATH must not contain `guard-goenv`.
- G3a/G3b (replace jvm's init/doctor cases — this project has no such
  entry): a volatile **copy of a plain `go build` exe** (source default
  `Bootstrap=on`; `$EXE` is a dev build whose ldflags `Bootstrap=off` would
  block the write at the switch layer and never exercise the position
  branch) runs `version` through the GOCACHE env branch and the
  redirected-LOCALAPPDATA default-root branch → exit 0 and no corresponding
  PATH entry.
- Self-clean fallback: `assert_path_absent` removes the polluted entries
  (raw `REG_EXPAND_SZ` value preserved, unexpanded) before failing, so a
  regression degrades to "failure + clean machine".

Gate rationale: the assertions only read the registry, but a regressed guard
would really append the scratch path to the user PATH before the assertion
fires — per the project rule, registry-touching tests run only on the
isolated CI VM (`CIV_TEST_REGISTRY=1`, never on a developer machine by
default). `ci.yml`'s online-smoke job sets it; the unit-test job already
does.

Verification commands: `gofmt -l internal/ main.go`, `go vet ./...`,
`go test ./...`, `go test -race ./internal/app/ ./internal/env/`,
`bash -n scripts/integration-test.sh`.

### 7. Wrong vs Correct

#### Wrong

```go
// Only checks the system Temp dir: a hot-cache go run slips through and the
// build-cache directory lands in the user PATH.
func BootstrapEnabled() bool {
    exe, _ := os.Executable()
    return !strings.HasPrefix(strings.ToLower(exe), strings.ToLower(os.TempDir()))
}
```

#### Correct

```go
func BootstrapEnabled() bool {
    return bootstrapEnabled(currentExe(), os.Getenv("CIV_NO_BOOTSTRAP"), currentVolatileDirs())
}
// currentVolatileDirs = Temp + GOTMPDIR + GOCACHE + default go-build root
// (env var > go env file > default); future write entries reuse the same
// position check instead of re-implementing path math.
```

---

## Common Pitfalls

> **Warning**: inside a `go run` child process `GOCACHE` is empty even when
> the hot-cache exe sits under `{UserCacheDir}\go-build`. The default root
> must be reconstructed; reading only the environment misjudges.

> **Warning**: `go env -w GOCACHE=...` persists to `%AppData%\go\env`
> (UserConfigDir) and never enters the environment; checking only env vars
> misses this persisted configuration. `GOROOT/go.env` is not parsed (it
> needs the go install path and normally holds neither key).

> **Warning**: `os.TempDir()` may return an 8.3 short name while
> `os.Executable()` returns the long form (or vice versa) — compare only
> after `normalizePath`, never raw strings.

> **Warning**: `go test` binaries themselves live under Temp/the build
> cache, so `exeInVolatileDir(currentExe(), ...)` is true inside tests.
> Tests must drive the pure functions with explicit parameters, never the
> real environment-dependent wrappers.

> **Warning**: when changing the skipped-location set, sync the startup
> comment in `main.go` (system Temp / GOTMPDIR / GOCACHE / build cache /
> go env persisted config) so the comment cannot go stale.

> **Warning**: `reg add` from Git Bash needs its `/v /t /d /f` switches
> protected from MSYS2 path conversion (`MSYS2_ARG_CONV_EXCL='*'` in the
> self-clean helper), or the switches are rewritten into Windows paths.
