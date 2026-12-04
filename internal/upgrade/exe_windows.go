//go:build windows

package upgrade

// exeName is the agreed executable file name inside the zip (matches BINARY
// in the Makefile). Windows archives carry civ.exe; the _other twin declares
// "civ" for unix archives.
const exeName = "civ.exe"

// prepareExtracted finalizes the freshly extracted replacement before the
// rename swap. Windows needs no mode bits — a file is runnable by name — so
// this is a no-op; the unix twin applies 0755.
func prepareExtracted(path string) error { return nil }
