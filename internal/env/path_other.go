//go:build !windows

// Package env is a no-op stub off Windows: user PATH setup belongs to the
// installer or the user's shell profile, never to the binary itself (the
// Windows twin persists the exe directory into the registry-backed
// HKCU\Environment). The stub trio keeps main's startup maintenance and the
// unbootstrap hook compiling unchanged on every GOOS, so no platform branch
// is needed at the call sites.
package env

// Persist is a no-op off Windows: there is no registry-backed per-user
// environment to write. PATH changes are owned by the installer or the
// user's shell profile, so the binary never mutates them.
func Persist(name, value string) error { return nil }

// EnsureUserPath is a no-op off Windows: PATH self-registration is a Windows
// concept, so startup maintenance has nothing to do here. Returning nil keeps
// the caller's "bootstrap must never be fatal" contract intact.
func EnsureUserPath() error { return nil }

// RemoveUserPath is a no-op off Windows: with nothing ever registered, there
// is nothing to remove. main's unbootstrap hook reports the platform as a
// no-op before this stub is ever reached.
func RemoveUserPath() error { return nil }
