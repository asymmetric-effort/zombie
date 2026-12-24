package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// TestCheckBuildDirReadDirError verifies error when build dir cannot be read.
func TestCheckBuildDirReadDirError(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(subDir, 0o000); err != nil {
		t.Skip("cannot change permissions")
	}
	defer os.Chmod(subDir, 0o755)

	err := checkBuildDir(subDir)
	if err == nil {
		t.Error("expected error for unreadable directory")
	}
	if !strings.Contains(err.Error(), "reading build directory") {
		t.Errorf("unexpected error: %v", err)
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

// TestHasGoTestFilesSubdir verifies directories are skipped.
func TestHasGoTestFilesSubdir(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if hasGoTestFiles(dir) {
		t.Error("expected false with only subdirectories")
	}
}

// TestHasGoTestFilesShortName verifies files with short names are not matched.
func TestHasGoTestFilesShortName(t *testing.T) {
	dir := t.TempDir()
	// File name shorter than "_test.go" (8 chars)
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasGoTestFiles(dir) {
		t.Error("expected false for short file name")
	}
}

// TestRunMissingBuildDir verifies Run returns error when build dir missing.
func TestRunMissingBuildDir(t *testing.T) {
	dir := t.TempDir()
	err := Run(dir)
	if err == nil {
		t.Error("expected error when build/bin does not exist")
	}
}

// TestRunNoE2EDir verifies Run returns nil when test/e2e/ missing.
func TestRunNoE2EDir(t *testing.T) {
	dir := t.TempDir()
	buildBinDir := filepath.Join(dir, "build", "bin")
	if err := os.MkdirAll(buildBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildBinDir, "binary"), []byte("elf"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err != nil {
		t.Errorf("expected nil (skip), got: %v", err)
	}
}

// TestRunE2EDirIsFile verifies Run skips when test/e2e is a file.
func TestRunE2EDirIsFile(t *testing.T) {
	dir := t.TempDir()
	buildBinDir := filepath.Join(dir, "build", "bin")
	if err := os.MkdirAll(buildBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildBinDir, "binary"), []byte("elf"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Create test/e2e as a file, not directory.
	if err := os.MkdirAll(filepath.Join(dir, "test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test", "e2e"), []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err != nil {
		t.Errorf("expected nil (skip), got: %v", err)
	}
}

// TestRunNoTestFiles verifies Run returns nil when no test files.
func TestRunNoTestFiles(t *testing.T) {
	dir := t.TempDir()
	buildBinDir := filepath.Join(dir, "build", "bin")
	if err := os.MkdirAll(buildBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildBinDir, "binary"), []byte("elf"), 0o755); err != nil {
		t.Fatal(err)
	}
	e2eDir := filepath.Join(dir, "test", "e2e")
	if err := os.MkdirAll(e2eDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// No test files in e2e dir.

	err := Run(dir)
	if err != nil {
		t.Errorf("expected nil, got: %v", err)
	}
}

// TestRunMockedSuccess verifies Run succeeds with mock runner.
func TestRunMockedSuccess(t *testing.T) {
	orig := e2eCmdRunner
	defer func() { e2eCmdRunner = orig }()

	e2eCmdRunner = func(dir string, env []string, name string, args ...string) error {
		return nil
	}

	dir := t.TempDir()
	buildBinDir := filepath.Join(dir, "build", "bin")
	if err := os.MkdirAll(buildBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildBinDir, "binary"), []byte("elf"), 0o755); err != nil {
		t.Fatal(err)
	}
	e2eDir := filepath.Join(dir, "test", "e2e")
	if err := os.MkdirAll(e2eDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e2eDir, "smoke_test.go"), []byte("package e2e"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockedFails verifies Run returns error on test failure.
func TestRunMockedFails(t *testing.T) {
	orig := e2eCmdRunner
	defer func() { e2eCmdRunner = orig }()

	e2eCmdRunner = func(dir string, env []string, name string, args ...string) error {
		return fmt.Errorf("test failed")
	}

	dir := t.TempDir()
	buildBinDir := filepath.Join(dir, "build", "bin")
	if err := os.MkdirAll(buildBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildBinDir, "binary"), []byte("elf"), 0o755); err != nil {
		t.Fatal(err)
	}
	e2eDir := filepath.Join(dir, "test", "e2e")
	if err := os.MkdirAll(e2eDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e2eDir, "smoke_test.go"), []byte("package e2e"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "e2e tests failed") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestDefaultE2ECmdRunnerError verifies the default runner.
func TestDefaultE2ECmdRunnerError(t *testing.T) {
	err := defaultE2ECmdRunner("", nil, "nonexistent-command-xyz-123")
	if err == nil {
		t.Error("expected error for nonexistent command")
	}
}

// TestDefaultE2ECmdRunnerSuccess verifies the default runner with true.
func TestDefaultE2ECmdRunnerSuccess(t *testing.T) {
	err := defaultE2ECmdRunner("", nil, "true")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}
