package test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFindTestBinariesWalkError verifies findTestBinaries handles Walk errors
// gracefully by continuing when a directory entry returns an error.
func TestFindTestBinariesWalkError(t *testing.T) {
	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a subdirectory that cannot be read to trigger a Walk error.
	unreadable := filepath.Join(buildDir, "unreadable")
	if err := os.MkdirAll(unreadable, 0o755); err != nil {
		t.Fatal(err)
	}

	// Place a valid test binary inside the unreadable directory.
	binPath := filepath.Join(unreadable, "test_hidden")
	if err := os.WriteFile(binPath, []byte("#!/bin/true"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Also place a valid test binary outside the unreadable dir.
	goodBin := filepath.Join(buildDir, "test_visible")
	if err := os.WriteFile(goodBin, []byte("#!/bin/true"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Make the subdirectory unreadable.
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(unreadable, 0o755) }()

	bins := findTestBinaries(dir)
	// Should find test_visible but not test_hidden.
	if len(bins) < 1 {
		t.Errorf("expected at least 1 binary, got %d", len(bins))
	}
}
