package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFindRepoRootNotFound verifies FindRepoRoot returns an error when
// no go.mod is found (walks to filesystem root).
func TestFindRepoRootNotFound100(t *testing.T) {
	// Change to a directory that has no go.mod in any ancestor.
	dir := t.TempDir()
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	_, err = FindRepoRoot()
	if err == nil {
		t.Error("expected error when no go.mod found")
	}
}

// TestFindRepoRootSuccess verifies FindRepoRoot finds the directory with go.mod.
func TestFindRepoRootSuccess100(t *testing.T) {
	dir := t.TempDir()
	// Create a go.mod in the temp directory.
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Create a subdirectory and chdir into it.
	sub := filepath.Join(dir, "sub", "deep")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	if err := os.Chdir(sub); err != nil {
		t.Fatal(err)
	}

	root, err := FindRepoRoot()
	if err != nil {
		t.Fatalf("FindRepoRoot: %v", err)
	}
	if root != dir {
		t.Errorf("FindRepoRoot = %q, want %q", root, dir)
	}
}
