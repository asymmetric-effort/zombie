package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCheckBuildDirMissing verifies error when build dir does not exist.
func TestCheckBuildDirMissing(t *testing.T) {
	err := checkBuildDir("/nonexistent/build/bin")
	if err == nil {
		t.Error("expected error for missing build directory")
	}
}

// TestCheckBuildDirNotDirectory verifies error when path is not a directory.
func TestCheckBuildDirNotDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notadir")
	if err := os.WriteFile(file, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := checkBuildDir(file)
	if err == nil {
		t.Error("expected error when path is a file")
	}
}

// TestCheckBuildDirEmpty verifies error when build dir is empty.
func TestCheckBuildDirEmpty(t *testing.T) {
	dir := t.TempDir()
	err := checkBuildDir(dir)
	if err == nil {
		t.Error("expected error for empty build directory")
	}
}

// TestCheckBuildDirOnlyDirs verifies error when build dir contains only directories.
func TestCheckBuildDirOnlyDirs(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := checkBuildDir(dir)
	if err == nil {
		t.Error("expected error when build dir has only subdirectories")
	}
}

// TestCheckBuildDirWithFiles verifies success when build dir has files.
func TestCheckBuildDirWithFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "binary"), []byte("elf"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := checkBuildDir(dir)
	if err != nil {
		t.Errorf("expected nil error, got: %v", err)
	}
}

// TestHasGoTestFiles verifies detection of Go test files.
func TestHasGoTestFiles(t *testing.T) {
	dir := t.TempDir()

	// Empty directory.
	if hasGoTestFiles(dir) {
		t.Error("expected false for empty directory")
	}

	// Directory with non-test file.
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasGoTestFiles(dir) {
		t.Error("expected false without test files")
	}

	// Add a test file.
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasGoTestFiles(dir) {
		t.Error("expected true with test file")
	}
}

// TestHasGoTestFilesNonexistentDir verifies false for missing directory.
func TestHasGoTestFilesNonexistentDir(t *testing.T) {
	if hasGoTestFiles("/nonexistent/dir") {
		t.Error("expected false for nonexistent directory")
	}
}

// TestRunMissingBuildDir verifies Run returns nil when build dir missing.
func TestRunMissingBuildDir(t *testing.T) {
	dir := t.TempDir()
	// build/bin does not exist, so Run should return an error.
	err := Run(dir)
	if err == nil {
		t.Error("expected error when build/bin does not exist")
	}
}
