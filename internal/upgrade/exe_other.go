//go:build !windows

package upgrade

import "os"

// exeName is the agreed executable file name inside the zip (matches BINARY
// in the Makefile). Unix archives carry civ with no extension; the _windows
// twin declares "civ.exe".
const exeName = "civ"

// prepareExtracted marks the freshly extracted replacement executable. The
// zip entries deliberately pin mode 0644 (scripts/zipfile stays
// deterministic) and os.CreateTemp creates the file 0600, while the rename
// swap preserves whatever mode the temp file has — so without this chmod the
// upgraded civ would not run. Consumers, not archive metadata, own
// executable permissions.
func prepareExtracted(path string) error {
	return os.Chmod(path, 0o755)
}
