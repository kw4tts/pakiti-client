package version

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDetectDrift feeds a synthetic tree, so the detector itself is tested and not just the
// happy path (the happy path runs from main_test.go, where the repository root is ".").
func TestDetectDrift(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("packaging/rpm/pakiti-client.spec", "Name: x\nVersion:\t9.9.9\n")
	write("packaging/deb/debian/changelog", "pakiti-client (9.9.9-1) stable; urgency=low\n")
	write("Makefile", "VERSION      ?= "+Version+"\n")

	bad := CheckRelease(dir)
	if len(bad) != 2 {
		t.Fatalf("mismatches = %v, want 2", bad)
	}
}

// TestMissingSpotIsReported covers a packaging file that vanished or lost its version line.
func TestMissingSpotIsReported(t *testing.T) {
	if bad := CheckRelease(t.TempDir()); len(bad) != len(ReleaseSpots()) {
		t.Fatalf("mismatches = %v, want one per spot", bad)
	}
}
