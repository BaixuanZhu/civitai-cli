package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestBootstrapSupported_MatchesPlatform pins the compile-time const pair in
// the longpath files: true exactly on Windows, false on every other GOOS
// (task 12-04-unix-portability-ci-guard C1-AC1). This is the platform gate
// main's unbootstrap hook and BootstrapEnabled's short-circuit both consult.
func TestBootstrapSupported_MatchesPlatform(t *testing.T) {
	want := runtime.GOOS == "windows"
	if got := BootstrapSupported(); got != want {
		t.Errorf("BootstrapSupported() = %v on %s, want %v", got, runtime.GOOS, want)
	}
}

// The Windows-path-semantics tables (TestIsUnderDir_Behavior,
// TestExeInVolatileDir_Behavior, TestBootstrapEnabled_Behavior,
// TestVolatileDirs_Behavior) live in bootstrap_windows_test.go behind the
// windows build tag: they pin behavior that executes only on Windows, and
// their backslash/absolute-path expectations cannot hold under unix path
// rules. The tests below are platform-neutral and run on every GOOS.

// TestGoEnvFileDirs_Behavior verifies the go env file parsing: only GOCACHE /
// GOTMPDIR are read, the last repeated key wins, CRLF \r is stripped,
// comments/malformed lines/lowercase keys are ignored, values are kept
// verbatim, and a missing file or empty path yields empty results.
func TestGoEnvFileDirs_Behavior(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name       string
		content    string
		create     bool
		wantCache  string
		wantTmpDir string
	}{
		{
			name:       "basic GOCACHE and GOTMPDIR parsing",
			content:    "GOCACHE=C:\\cache\\go-build\nGOTMPDIR=D:\\tmp\n",
			create:     true,
			wantCache:  `C:\cache\go-build`,
			wantTmpDir: `D:\tmp`,
		},
		{
			name:       "last repeated key wins",
			content:    "GOCACHE=C:\\first\nGOCACHE=C:\\second\nGOTMPDIR=D:\\first-tmp\nGOTMPDIR=D:\\second-tmp\n",
			create:     true,
			wantCache:  `C:\second`,
			wantTmpDir: `D:\second-tmp`,
		},
		{
			name:       "CRLF line endings stripped",
			content:    "GOCACHE=C:\\crlf\r\nGOTMPDIR=D:\\crlf-tmp\r\n",
			create:     true,
			wantCache:  `C:\crlf`,
			wantTmpDir: `D:\crlf-tmp`,
		},
		{
			name:       "comments/malformed/lowercase keys ignored",
			content:    "# GOCACHE=C:\\commented\nGOCACHE=C:\\real\nnoequals\n=value\n GOCACHE=C:\\leading-space\nGOTMPDIR=\nGO111MODULE=on\n",
			create:     true,
			wantCache:  `C:\real`,
			wantTmpDir: "",
		},
		{
			name:      "spaces inside the value kept verbatim",
			content:   "GOCACHE=C:\\Program Files\\go-build\n",
			create:    true,
			wantCache: `C:\Program Files\go-build`,
		},
		{
			name:       "empty GOTMPDIR value treated as unset",
			content:    "GOTMPDIR=\n",
			create:     true,
			wantCache:  "",
			wantTmpDir: "",
		},
		{
			name:      "GOCACHE=off returned verbatim (volatileDirs skips it)",
			content:   "GOCACHE=off\n",
			create:    true,
			wantCache: "off",
		},
		{
			name:       "missing file yields empty results",
			create:     false,
			wantCache:  "",
			wantTmpDir: "",
		},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(dir, fmt.Sprintf("goenv-%d", i))
			if tt.create {
				if err := os.WriteFile(file, []byte(tt.content), 0o600); err != nil {
					t.Fatalf("write temp go env file failed: %v", err)
				}
			}
			gotCache, gotTmpDir := goEnvFileDirs(file)
			if gotCache != tt.wantCache || gotTmpDir != tt.wantTmpDir {
				t.Errorf("goEnvFileDirs(%q) = (%q, %q), want (%q, %q)",
					file, gotCache, gotTmpDir, tt.wantCache, tt.wantTmpDir)
			}
		})
	}

	// An empty file arg returns empty immediately without reading the default
	// location.
	if gotCache, gotTmpDir := goEnvFileDirs(""); gotCache != "" || gotTmpDir != "" {
		t.Errorf("goEnvFileDirs(\"\") = (%q, %q), want (\"\", \"\")", gotCache, gotTmpDir)
	}
}

// TestCurrentVolatileDirs_Behavior verifies the three-source merge: env vars
// override the go env file values, and GOENV=off keeps the file values out
// (t.Setenv excludes t.Parallel, so this test does not run in parallel).
func TestCurrentVolatileDirs_Behavior(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, "goenv")
	fileCache := filepath.Join(dir, "file-cache")
	fileTmp := filepath.Join(dir, "file-tmp")
	content := "GOCACHE=" + fileCache + "\nGOTMPDIR=" + fileTmp + "\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp go env file failed: %v", err)
	}

	t.Setenv("GOENV", envFile)
	envCache := filepath.Join(dir, "env-cache")
	envTmp := filepath.Join(dir, "env-tmp")
	t.Setenv("GOCACHE", envCache)
	t.Setenv("GOTMPDIR", envTmp)

	dirs := currentVolatileDirs()
	if !hasDir(dirs, envCache) {
		t.Errorf("env GOCACHE=%q should appear in the volatile roots: %q", envCache, dirs)
	}
	if !hasDir(dirs, envTmp) {
		t.Errorf("env GOTMPDIR=%q should appear in the volatile roots: %q", envTmp, dirs)
	}
	if hasDir(dirs, fileCache) {
		t.Errorf("env GOCACHE should override the go env file value, but %q appeared: %q", fileCache, dirs)
	}
	if hasDir(dirs, fileTmp) {
		t.Errorf("env GOTMPDIR should override the go env file value, but %q appeared: %q", fileTmp, dirs)
	}

	// GOENV=off disables the go env file; with the env vars cleared the file
	// values must no longer appear.
	t.Setenv("GOENV", "off")
	t.Setenv("GOCACHE", "")
	t.Setenv("GOTMPDIR", "")
	dirs = currentVolatileDirs()
	if hasDir(dirs, fileCache) || hasDir(dirs, fileTmp) {
		t.Errorf("GOENV=off must not read the go env file values: %q", dirs)
	}
}

// hasDir reports whether the volatile root set (after normalization)
// contains the given directory (test helper).
func hasDir(dirs []string, want string) bool {
	w := normalizePath(want)
	for _, dir := range dirs {
		if normalizePath(dir) == w {
			return true
		}
	}
	return false
}
