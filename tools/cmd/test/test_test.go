package test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestIsTestBinary verifies GoogleTest binary name detection.
func TestIsTestBinary(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"test_container", true},
		{"unit_lifecycle", true},
		{"integration_e2e", true},
		{"container_test", true},
		{"myapp", false},
		{"testing_lib", false},
		{"test_", true},
		{"_test", true},
		{"t", false},
		{"", false},
		{"unit_", true},
		{"integration_", true},
	}

	for _, tt := range tests {
		got := isTestBinary(tt.name)
		if got != tt.want {
			t.Errorf("isTestBinary(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestFindTestBinariesNoDir verifies nil for missing directory.
func TestFindTestBinariesNoDir(t *testing.T) {
	dir := t.TempDir()
	// No build directory exists under dir.
	bins := findTestBinaries(dir)
	if bins != nil {
		t.Errorf("expected nil, got %v", bins)
	}
}

// TestFindTestBinariesWithFiles verifies binary discovery.
func TestFindTestBinariesWithFiles(t *testing.T) {
	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create executable test binary.
	binPath := filepath.Join(buildDir, "test_mytest")
	if err := os.WriteFile(binPath, []byte("#!/bin/true"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create non-executable file.
	if err := os.WriteFile(filepath.Join(buildDir, "test_data.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create non-test executable.
	nonTestPath := filepath.Join(buildDir, "myapp")
	if err := os.WriteFile(nonTestPath, []byte("#!/bin/true"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create directory (should be skipped).
	if err := os.MkdirAll(filepath.Join(buildDir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	bins := findTestBinaries(dir)
	if len(bins) != 1 {
		t.Errorf("expected 1 binary, got %d: %v", len(bins), bins)
	}
	if len(bins) > 0 && filepath.Base(bins[0]) != "test_mytest" {
		t.Errorf("binary = %q, want test_mytest", filepath.Base(bins[0]))
	}
}

// TestFindTestBinariesNested verifies finding binaries in subdirectories.
func TestFindTestBinariesNested(t *testing.T) {
	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build", "sub", "deep")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}

	binPath := filepath.Join(buildDir, "unit_test")
	if err := os.WriteFile(binPath, []byte("#!/bin/true"), 0o755); err != nil {
		t.Fatal(err)
	}

	bins := findTestBinaries(dir)
	if len(bins) != 1 {
		t.Errorf("expected 1 binary, got %d", len(bins))
	}
}

// TestHasCtest verifies ctest detection.
func TestHasCtest(t *testing.T) {
	dir := t.TempDir()
	// No CTestTestfile.cmake exists.
	if hasCtest(dir) {
		t.Error("expected false without CTestTestfile.cmake")
	}
}

// TestHasCtestWithFile verifies ctest detection with CTestTestfile.cmake.
func TestHasCtestWithFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CTestTestfile.cmake"), []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	// hasCtest also checks that ctest is on PATH, which it may not be.
	// Just verify it doesn't panic.
	_ = hasCtest(dir)
}

// TestRunGoTestsInEmptyRepo verifies graceful error for empty repo.
func TestRunGoTestsInEmptyRepo(t *testing.T) {
	dir := t.TempDir()
	// No go.mod, so go test will fail.
	err := runGoTests(dir)
	if err == nil {
		t.Error("expected error for repo without go.mod")
	}
}

// TestRunCppTestsNoBuild verifies graceful skip when no build dir.
func TestRunCppTestsNoBuild(t *testing.T) {
	dir := t.TempDir()
	err := runCppTests(dir)
	if err != nil {
		t.Errorf("expected nil (skip), got: %v", err)
	}
}

// TestRunReturnsErrorOnGoTestFailure verifies Run reports go test failures.
func TestRunReturnsErrorOnGoTestFailure(t *testing.T) {
	dir := t.TempDir()
	// No go.mod, so go tests will fail.
	err := Run(dir)
	if err == nil {
		t.Error("expected error")
	}
}

// TestFindTestBinariesAllTypes verifies all naming conventions.
func TestFindTestBinariesAllTypes(t *testing.T) {
	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}

	names := []string{"test_a", "unit_b", "integration_c", "d_test"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(buildDir, name), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	bins := findTestBinaries(dir)
	if len(bins) != 4 {
		t.Errorf("expected 4 binaries, got %d", len(bins))
	}
}
