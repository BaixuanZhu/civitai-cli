package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestIsUnderDir_Behavior is the table-driven check of the directory
// containment test (inputs are pre-normalized forms; short/long-name
// expansion itself is normalizePath's job via GetLongPathName).
func TestIsUnderDir_Behavior(t *testing.T) {
	temp := `C:\Users\tester\AppData\Local\Temp`
	tests := []struct {
		name string
		exe  string
		dir  string
		want bool
	}{
		{"go run cold-cache temp binary", `C:\Users\tester\AppData\Local\Temp\go-build123\b001\exe\civ.exe`, temp, true},
		{"exe directly under Temp", `C:\Users\tester\AppData\Local\Temp\civ.exe`, temp, true},
		{"exe is the Temp dir itself (boundary)", temp, temp, true},
		{"case-insensitive match", `c:\users\tester\appdata\local\temp\CIV.EXE`, temp, true},
		{"forward slashes normalized", `C:/Users/tester/AppData/Local/Temp/civ.exe`, temp, true},
		{"dir arg with trailing separator", `C:\Users\tester\AppData\Local\Temp\civ.exe`, temp + `\`, true},
		{"install dir unaffected", `D:\Program Files\civ\civ.exe`, temp, false},
		{"LocalAppData programs dir unaffected", `C:\Users\tester\AppData\Local\Programs\civ\civ.exe`, temp, false},
		{"prefix trap: Temp2 is not under Temp", `C:\Users\tester\AppData\Local\Temp2\civ.exe`, temp, false},
		{"dev directory unaffected", `D:\code\civitai-cli\dist\amd64\civ.exe`, temp, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isUnderDir(tt.exe, tt.dir); got != tt.want {
				t.Errorf("isUnderDir(%q, %q) = %v, want %v", tt.exe, tt.dir, got, tt.want)
			}
		})
	}
}

// TestExeInVolatileDir_Behavior is the table-driven check of the pure
// volatile-root decision core: the hot-cache default root, a custom GOCACHE,
// and GOTMPDIR hit; install dirs, go\bin, and an empty exe do not.
func TestExeInVolatileDir_Behavior(t *testing.T) {
	temp := `C:\Users\tester\AppData\Local\Temp`
	userCache := `C:\Users\tester\AppData\Local`
	dirs := []string{
		temp,
		`D:\gotmp`,
		`C:\Users\tester\AppData\Local\CustomCache`,
		filepath.Join(userCache, "go-build"),
	}
	tests := []struct {
		name string
		exe  string
		want bool
	}{
		{"hot-cache default build root", filepath.Join(userCache, "go-build", "55", "0123abcd-d", "civ.exe"), true},
		{"custom GOCACHE -d directory", `C:\Users\tester\AppData\Local\CustomCache\55\0123abcd-d\civ.exe`, true},
		{"cold-cache exe under GOTMPDIR", `D:\gotmp\go-build123\b001\exe\civ.exe`, true},
		{"cold-cache exe under system Temp", filepath.Join(temp, "go-build123", "b001", "exe", "civ.exe"), true},
		{"install dir", `D:\Program Files\civ\civ.exe`, false},
		{"go install go\\bin", `C:\Users\tester\go\bin\civ.exe`, false},
		{"empty exe is not volatile", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := exeInVolatileDir(tt.exe, dirs); got != tt.want {
				t.Errorf("exeInVolatileDir(%q, dirs) = %v, want %v", tt.exe, got, tt.want)
			}
		})
	}
}

// TestBootstrapEnabled_Behavior is the table-driven check of the three-layer
// decision: env switch > ldflags var > volatile-dir guard.
func TestBootstrapEnabled_Behavior(t *testing.T) {
	temp := `C:\Users\tester\AppData\Local\Temp`
	userCache := `C:\Users\tester\AppData\Local`
	customCache := `C:\Users\tester\AppData\Local\CustomCache`
	goTmp := `D:\gotmp`
	dirs := []string{temp, goTmp, customCache, filepath.Join(userCache, "go-build")}
	tests := []struct {
		name      string
		bootstrap string // ldflags-injected value
		noBootEnv string // CIV_NO_BOOTSTRAP
		exe       string // own exe path
		want      bool
	}{
		{"release build + install dir", "on", "", `D:\Program Files\civ\civ.exe`, true},
		{"release build + dev dir (go build from source)", "on", "", `D:\code\civitai-cli\civ.exe`, true},
		{"dev build (ldflags off)", "off", "", `D:\code\civitai-cli\dist\amd64\civ.exe`, false},
		{"env switch disables", "on", "1", `D:\Program Files\civ\civ.exe`, false},
		{"env whitespace-only treated as unset", "on", "   ", `D:\Program Files\civ\civ.exe`, true},
		{"go run cold-cache temp binary blocked", "on", "", temp + `\go-build123\b001\exe\civ.exe`, false},
		{"go run hot-cache default build root blocked", "on", "", userCache + `\go-build\55\0123abcd-d\civ.exe`, false},
		{"custom GOCACHE hot-cache exe blocked", "on", "", customCache + `\55\0123abcd-d\civ.exe`, false},
		{"GOTMPDIR cold-cache exe blocked", "on", "", goTmp + `\go-build42\b001\exe\civ.exe`, false},
		{"go install go\\bin still bootstraps", "on", "", `C:\Users\tester\go\bin\civ.exe`, true},
		{"prefix trap: go-build2 is not under go-build", "on", "", userCache + `\go-build2\civ.exe`, true},
		{"volatile root itself (boundary)", "on", "", temp, false},
		{"case-insensitive Temp match", "on", "", `c:\users\tester\appdata\local\temp\civ.exe`, false},
		{"exe lookup failure does not block", "on", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			old := Bootstrap
			Bootstrap = tt.bootstrap
			defer func() { Bootstrap = old }()
			if got := bootstrapEnabled(tt.exe, tt.noBootEnv, dirs); got != tt.want {
				t.Errorf("bootstrapEnabled(%q, %q, dirs) = %v, want %v (Bootstrap=%q)",
					tt.exe, tt.noBootEnv, got, tt.want, tt.bootstrap)
			}
		})
	}
}

// TestVolatileDirs_Behavior is the table-driven check of the volatile-root
// collection rules: order, empty-value skips, GOCACHE=off, unavailable
// UserCacheDir, and relative-path expansion.
func TestVolatileDirs_Behavior(t *testing.T) {
	temp := `C:\Users\tester\AppData\Local\Temp`
	userCache := `C:\Users\tester\AppData\Local`
	defaultBuildRoot := filepath.Join(userCache, "go-build")
	absOf := func(p string) string {
		abs, err := filepath.Abs(p)
		if err != nil {
			t.Fatalf("filepath.Abs(%q) failed: %v", p, err)
		}
		return abs
	}
	relTemp, relTmp, relCache := absOf("rel-temp"), absOf("rel-tmp"), absOf("rel-cache")
	tests := []struct {
		name         string
		tempDir      string
		goTmpDir     string
		goCache      string
		userCacheDir string
		want         []string
	}{
		{"default roots: Temp + default build cache", temp, "", "", userCache, []string{temp, defaultBuildRoot}},
		{"GOTMPDIR and GOCACHE appended in order", temp, `D:\gotmp`, `D:\cache`, userCache, []string{temp, `D:\gotmp`, `D:\cache`, defaultBuildRoot}},
		{"GOCACHE=off lowercase skipped", temp, "", "off", userCache, []string{temp, defaultBuildRoot}},
		{"GOCACHE=OFF uppercase skipped too", temp, "", "OFF", userCache, []string{temp, defaultBuildRoot}},
		{"all empty values skipped", "", "", "", "", []string{}},
		{"empty UserCacheDir keeps only Temp", temp, "", "", "", []string{temp}},
		{"relative paths expanded against cwd", "rel-temp", "rel-tmp", "rel-cache", "", []string{relTemp, relTmp, relCache}},
		{"surrounding whitespace trimmed", "  " + temp + "  ", "", "", "", []string{temp}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := volatileDirs(tt.tempDir, tt.goTmpDir, tt.goCache, tt.userCacheDir)
			if !slices.Equal(got, tt.want) {
				t.Errorf("volatileDirs(%q, %q, %q, %q) =\n  %q\nwant\n  %q",
					tt.tempDir, tt.goTmpDir, tt.goCache, tt.userCacheDir, got, tt.want)
			}
		})
	}
}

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
