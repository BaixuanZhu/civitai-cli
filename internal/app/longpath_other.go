//go:build !windows

package app

// bootstrapSupported is the compile-time platform gate for PATH
// self-registration: false off Windows, where PATH setup belongs to the
// installer or the user's shell profile, not the binary. BootstrapEnabled
// short-circuits to false on this const, so the volatile-dir guard and
// CIV_NO_BOOTSTRAP stay Windows-only concerns by construction.
const bootstrapSupported = false

// longPathName is a no-op off Windows: POSIX filesystems have no 8.3
// short-name aliases, so there is nothing to expand. Returning "" tells
// normalizePath to fall back to its Clean+lowercase form.
func longPathName(p string) string { return "" }
