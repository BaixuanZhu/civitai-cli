//go:build windows

package app

import (
	"path/filepath"
	"slices"
	"testing"
)

// This file is Windows-tagged because the tables below pin Windows path
// semantics: backslash containment, case-insensitive comparison, and
// %LocalAppData%-rooted volatile dirs. The production logic they exercise
// (isUnderDir / exeInVolatileDir / bootstrapEnabled / volatileDirs) executes
// only on Windows — BootstrapEnabled short-circuits off Windows before any
// of it runs — and off Windows `\` is an ordinary byte while `C:\...` is a
// relative path, so these expectations cannot hold there. Keeping the tables
// behind the windows build tag preserves the Windows behavior pin byte-for-
// byte without asserting Windows-only shapes on the unix CI legs.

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
