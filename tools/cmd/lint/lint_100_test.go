package lint

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDiscoverFilesWalkError verifies discoverFiles returns an error when
// filepath.Walk encounters an error (e.g. permission denied on a subdirectory).
func TestDiscoverFilesWalkError100(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "restricted")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	// Write a file inside.
	if err := os.WriteFile(filepath.Join(sub, "file.go"), []byte("package a"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Remove execute permission on the subdirectory to cause Walk error.
	if err := os.Chmod(sub, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(sub, 0o700) // restore for cleanup

	_, err := discoverFiles(dir)
	if err == nil {
		t.Error("expected error from discoverFiles with inaccessible subdirectory")
	}
}

// TestCheckRestrictionsReadError verifies that a file that cannot be read is a
// failure, because it was not checked.
func TestCheckRestrictionsReadError(t *testing.T) {
	dir := t.TempDir()
	// Create a file, then make it unreadable.
	f := filepath.Join(dir, "myfile.txt")
	if err := os.WriteFile(f, []byte("#!not-a-shebang"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(f, 0o600)

	failures := checkRestrictions(dir, []string{"myfile.txt"})
	compareFailures(t, "myfile.txt", failures, []string{"1: cannot read file"})
}
