//go:build windows

package app

import "syscall"

// bootstrapSupported is the compile-time platform gate for PATH
// self-registration: true on Windows, where the startup bootstrap registers
// the exe directory into the registry-backed user PATH. The _other twin
// declares false; BootstrapEnabled short-circuits on it so off-Windows
// builds carry no bootstrap behavior by construction. A future OS family
// extends this pair with one more file.
const bootstrapSupported = true

// longPathName calls Win32 GetLongPathName to expand 8.3 short names
// (e.g. ZBXCOM~1 -> zbxComputer). os.TempDir() may return the short form while
// os.Executable() returns the long form (or vice versa); comparing without
// expansion mismatches. Returns "" on failure (path does not exist etc.).
func longPathName(p string) string {
	p16, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 4096)
	n, err := syscall.GetLongPathName(p16, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}
