package app

import (
	"os"
	"path/filepath"
	"strings"
)

// Bootstrap controls whether startup performs the silent bootstrap
// (registering the exe directory into the user PATH). Source default "on":
// binaries from plain go build / go install behave like release builds.
// Local dev builds get -X civitai-cli/internal/app.Bootstrap=off injected by
// the Makefile so dist/ artifacts do not pollute the user environment (an
// ldflags-injected var, same convention as Version).
var Bootstrap = "on"

// BootstrapEnabled reports whether this run should perform the startup
// bootstrap (called from the main startup flow). Off Windows it is false by
// construction (bootstrapSupported): PATH self-registration is a
// Windows-registry concept, and on other platforms the installer or the
// user's shell profile owns PATH. On Windows the volatile directory set
// covers the system Temp dir, GOTMPDIR, GOCACHE, the default build cache
// root {os.UserCacheDir()}\go-build, and directories persisted through the
// go env file (go env -w) — the three sources behind go run's cold-cache,
// hot-cache, and persisted-config layouts.
func BootstrapEnabled() bool {
	if !bootstrapSupported {
		return false
	}
	return bootstrapEnabled(currentExe(), os.Getenv("CIV_NO_BOOTSTRAP"), currentVolatileDirs())
}

// BootstrapSupported reports whether this platform supports PATH
// self-registration at all (the startup bootstrap and the `civ unbootstrap`
// reverse hook). main consults it to route unbootstrap to a "nothing to do"
// note off Windows instead of a registry operation that does not exist.
func BootstrapSupported() bool {
	return bootstrapSupported
}

// bootstrapEnabled is the bootstrap decision logic. Any hit disables it:
//  1. CIV_NO_BOOTSTRAP env var non-empty (explicit switch, any build)
//  2. Bootstrap=off injected via ldflags (make build dev artifacts)
//  3. The exe itself lives under a volatile directory (go run's cold-cache
//     Temp\go-build<N>, the hot-cache build-cache -d directory, or dirs
//     pointed at by GOTMPDIR / GOCACHE / the go env persisted config) —
//     registering an ephemeral location into PATH is guaranteed to become
//     a dead link
//
// Takes explicit params instead of reading globals (except the Bootstrap var,
// same convention as Version) for table-driven tests.
func bootstrapEnabled(exe, noBootEnv string, dirs []string) bool {
	if strings.TrimSpace(noBootEnv) != "" {
		return false
	}
	if Bootstrap == "off" {
		return false
	}
	if exe == "" {
		return true
	}
	return !exeInVolatileDir(exe, dirs)
}

// exeInVolatileDir reports whether exe is located under any volatile
// directory (an empty exe counts as "not volatile", matching the
// "lookup failure must not block" rule). Pure path comparison for
// table-driven tests.
func exeInVolatileDir(exe string, dirs []string) bool {
	if exe == "" {
		return false
	}
	for _, dir := range dirs {
		if isUnderDir(exe, dir) {
			return true
		}
	}
	return false
}

// currentExe returns the current process exe path; "" when location fails
// (which must not block the bootstrap).
func currentExe() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// currentVolatileDirs collects the directories treated as volatile for this
// run; it is the only place that reads the environment, keeping the decision
// core a pure function. GOCACHE / GOTMPDIR resolve with the same precedence
// as Go's cfg.Getenv (env var > go env file > default); the default build
// cache root {os.UserCacheDir()}\go-build is joined by volatileDirs.
func currentVolatileDirs() []string {
	goCache, goTmpDir := goEnvFileDirs(goEnvFile())
	if v := os.Getenv("GOCACHE"); v != "" {
		goCache = v
	}
	if v := os.Getenv("GOTMPDIR"); v != "" {
		goTmpDir = v
	}
	userCacheDir, err := os.UserCacheDir()
	if err != nil {
		userCacheDir = "" // skip the default cache root only when lookup fails
	}
	return volatileDirs(os.TempDir(), goTmpDir, goCache, userCacheDir)
}

// volatileDirs collects the volatile directories that must not trigger the
// bootstrap: the system Temp dir, GOTMPDIR, GOCACHE, and the default build
// cache root {UserCacheDir}\go-build.
// Collection rules:
//   - blank after TrimSpace -> skipped
//   - GOCACHE "off" (case-insensitive) -> skipped, it is not a directory
//   - relative paths are expanded with filepath.Abs against the current
//     working directory; expansion failure -> skipped
//   - empty UserCacheDir (lookup failure) -> the default cache root is not
//     added
//
// The default cache root is added unconditionally whenever UserCacheDir is
// available: a hot-cache go run executes its exe directly under that root
// while the child process has an empty GOCACHE env var, so the root must be
// reconstructed here. The return order is fixed (Temp -> GOTMPDIR -> GOCACHE
// -> default cache root); duplicates are allowed and do not affect the check.
func volatileDirs(tempDir, goTmpDir, goCache, userCacheDir string) []string {
	candidates := []string{tempDir, goTmpDir}
	if !strings.EqualFold(strings.TrimSpace(goCache), "off") {
		candidates = append(candidates, goCache)
	}
	if uc := strings.TrimSpace(userCacheDir); uc != "" {
		candidates = append(candidates, filepath.Join(uc, "go-build"))
	}
	dirs := make([]string, 0, len(candidates))
	for _, dir := range candidates {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		if !filepath.IsAbs(dir) {
			abs, err := filepath.Abs(dir)
			if err != nil {
				continue
			}
			dir = abs
		}
		dirs = append(dirs, dir)
	}
	return dirs
}

// goEnvFile returns the user go env file path: GOENV when it is non-empty
// and not "off", otherwise {os.UserConfigDir()}\go\env (on Windows that is
// %AppData%\go\env — distinct from UserCacheDir's %LocalAppData%);
// GOENV=off or a UserConfigDir failure returns "".
func goEnvFile() string {
	if file := os.Getenv("GOENV"); file != "" {
		if file == "off" {
			return ""
		}
		return file
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "go", "env")
}

// goEnvFileDirs parses GOCACHE / GOTMPDIR out of the go env file (the
// go env -w persisted config). The format matches Go's readEnvFile:
// KEY=VALUE lines whose key starts with A-Z (comments, blank lines, and
// malformed lines are ignored); the last occurrence of a repeated key wins;
// values are returned verbatim (no quote or variable expansion). A missing
// or unreadable file yields empty results. A trailing \r from CRLF line
// endings is stripped so a hand-edited file cannot smuggle it into a path.
func goEnvFileDirs(file string) (goCache, goTmpDir string) {
	if file == "" {
		return "", ""
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		key, value, ok := strings.Cut(line, "=")
		if !ok || key == "" || key[0] < 'A' || key[0] > 'Z' {
			continue
		}
		switch key {
		case "GOCACHE":
			goCache = value
		case "GOTMPDIR":
			goTmpDir = value
		}
	}
	return goCache, goTmpDir
}

// isUnderDir reports whether exe is located under dir (dir itself counts).
// Both sides are normalized first (8.3 long-name expansion + Clean +
// lowercase), then compared as e == d || HasPrefix(e, d+"\\") so a sibling
// like go-build2 is not a false positive. Takes explicit params for
// table-driven tests.
func isUnderDir(exe, dir string) bool {
	e := normalizePath(exe)
	d := normalizePath(dir)
	return e == d || strings.HasPrefix(e, d+`\`)
}

// normalizePath normalizes a Windows path for comparison: best-effort 8.3
// short-name expansion + Clean + lowercase. If expansion fails (path does not
// exist), falls back to the Clean+lowercase original. Only reached on
// Windows: BootstrapEnabled short-circuits off Windows, and longPathName's
// _other twin returns "" there.
func normalizePath(p string) string {
	if lp := longPathName(p); lp != "" {
		p = lp
	}
	return strings.ToLower(filepath.Clean(p))
}
