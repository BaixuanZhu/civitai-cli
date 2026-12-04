//go:build !windows

package app

import "testing"

// TestBootstrapEnabled_OffWindowsIsFalse pins the compile-time gate: off
// Windows, PATH self-registration does not exist, so BootstrapEnabled must
// be false by construction — regardless of env switches or the (volatile)
// location of the test binary itself. The short-circuit returns before any
// env read, so this stays hermetic.
func TestBootstrapEnabled_OffWindowsIsFalse(t *testing.T) {
	if BootstrapEnabled() {
		t.Error("BootstrapEnabled() = true off Windows, want false (PATH self-registration is Windows-only)")
	}
}

// TestLongPathName_Other pins the POSIX stub: no 8.3 short-name aliases
// exist off Windows, so the expansion always yields "" and normalizePath
// falls back to its Clean+lowercase form.
func TestLongPathName_Other(t *testing.T) {
	if got := longPathName("/tmp/whatever"); got != "" {
		t.Errorf("longPathName off Windows = %q, want \"\"", got)
	}
}
