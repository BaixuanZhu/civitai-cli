//go:build !windows

package upgrade

import (
	"os"
	"testing"
)

// TestExtractSingleExe_ExecutableBit pins the unix replacement contract:
// os.CreateTemp creates the extracted file 0600 and the rename swap
// preserves that mode, so extraction must chmod the replacement 0755 —
// otherwise the upgraded civ would not run (task
// 12-04-unix-portability-ci-guard C1-R3). Windows is excluded by the build
// tag: mode bits are not meaningful there and prepareExtracted is a no-op.
func TestExtractSingleExe_ExecutableBit(t *testing.T) {
	dir := t.TempDir()
	zipPath := writeTestZip(t, dir, map[string]string{exeName: "PAYLOAD"})

	out, err := extractSingleExe(zipPath, dir)
	if err != nil {
		t.Fatalf("extractSingleExe failed: %v", err)
	}
	defer os.Remove(out)

	info, err := os.Stat(out)
	if err != nil {
		t.Fatalf("stat extracted file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o755 {
		t.Errorf("extracted file mode = %o, want 755", perm)
	}
}
