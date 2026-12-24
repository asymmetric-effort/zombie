package test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// --- Mock-based tests ---

// TestRunGoTestsMocked verifies runGoTests with mock runner.
func TestRunGoTestsMocked(t *testing.T) {
	orig := testCmdRunner
	defer func() { testCmdRunner = orig }()

	testCmdRunner = func(dir string, name string, args ...string) error {
		return nil
	}
	err := runGoTests("/tmp")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunGoTestsMockedError verifies runGoTests error handling.
func TestRunGoTestsMockedError(t *testing.T) {
	orig := testCmdRunner
	defer func() { testCmdRunner = orig }()

	testCmdRunner = func(dir string, name string, args ...string) error {
		return fmt.Errorf("test failure")
	}
	err := runGoTests("/tmp")
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunCppTestsWithCtest verifies ctest path.
func TestRunCppTestsWithCtest(t *testing.T) {
	origRunner := testCmdRunner
	origLook := testLookPath
	defer func() {
		testCmdRunner = origRunner
		testLookPath = origLook
	}()

	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "CTestTestfile.cmake"), []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}

	testLookPath = func(name string) (string, error) {
		return "/usr/bin/ctest", nil
	}
	testCmdRunner = func(d string, name string, args ...string) error {
		return nil
	}

	err := runCppTests(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunCppTestsCtestFails verifies ctest failure handling.
func TestRunCppTestsCtestFails(t *testing.T) {
	origRunner := testCmdRunner
	origLook := testLookPath
	defer func() {
		testCmdRunner = origRunner
		testLookPath = origLook
	}()

	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "CTestTestfile.cmake"), []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}

	testLookPath = func(name string) (string, error) {
		return "/usr/bin/ctest", nil
	}
	testCmdRunner = func(d string, name string, args ...string) error {
		return fmt.Errorf("ctest failed")
	}

	err := runCppTests(dir)
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "ctest") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunCppTestsDirectBinaries verifies direct binary execution.
func TestRunCppTestsDirectBinaries(t *testing.T) {
	origRunner := testCmdRunner
	origLook := testLookPath
	defer func() {
		testCmdRunner = origRunner
		testLookPath = origLook
	}()

	testLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test_foo"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	testCmdRunner = func(d string, name string, args ...string) error {
		return nil
	}

	err := runCppTests(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunCppTestsDirectBinariesFail verifies direct binary execution failure.
func TestRunCppTestsDirectBinariesFail(t *testing.T) {
	origRunner := testCmdRunner
	origLook := testLookPath
	defer func() {
		testCmdRunner = origRunner
		testLookPath = origLook
	}()

	testLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test_foo"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	testCmdRunner = func(d string, name string, args ...string) error {
		return fmt.Errorf("binary crashed")
	}

	err := runCppTests(dir)
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "c++ test binaries failed") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunCppTestsNoBinaries verifies graceful skip when no binaries found.
func TestRunCppTestsNoBinaries(t *testing.T) {
	origLook := testLookPath
	defer func() { testLookPath = origLook }()

	testLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	err := runCppTests(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockedAllPass verifies Run when all tests pass.
func TestRunMockedAllPass(t *testing.T) {
	origRunner := testCmdRunner
	origLook := testLookPath
	defer func() {
		testCmdRunner = origRunner
		testLookPath = origLook
	}()

	testCmdRunner = func(dir string, name string, args ...string) error {
		return nil
	}
	testLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	err := Run(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockedGoFails verifies Run when Go tests fail.
func TestRunMockedGoFails(t *testing.T) {
	origRunner := testCmdRunner
	origLook := testLookPath
	defer func() {
		testCmdRunner = origRunner
		testLookPath = origLook
	}()

	testCmdRunner = func(dir string, name string, args ...string) error {
		if name == "go" {
			return fmt.Errorf("test failure")
		}
		return nil
	}
	testLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	err := Run(dir)
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "one or more test suites failed") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockedCppFails verifies Run when C++ tests fail.
func TestRunMockedCppFails(t *testing.T) {
	origRunner := testCmdRunner
	origLook := testLookPath
	defer func() {
		testCmdRunner = origRunner
		testLookPath = origLook
	}()

	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test_foo"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	testCmdRunner = func(d string, name string, args ...string) error {
		callNum++
		if name == "go" {
			return nil
		}
		// C++ binary fails.
		return fmt.Errorf("cpp test failed")
	}
	testLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunMockedBothFail verifies Run when both suites fail.
func TestRunMockedBothFail(t *testing.T) {
	origRunner := testCmdRunner
	origLook := testLookPath
	defer func() {
		testCmdRunner = origRunner
		testLookPath = origLook
	}()

	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test_foo"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	testCmdRunner = func(d string, name string, args ...string) error {
		return fmt.Errorf("failed")
	}
	testLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected error")
	}
}

// TestHasCtestMocked verifies hasCtest with mock lookpath.
func TestHasCtestMocked(t *testing.T) {
	origLook := testLookPath
	defer func() { testLookPath = origLook }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CTestTestfile.cmake"), []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}

	testLookPath = func(name string) (string, error) {
		return "/usr/bin/ctest", nil
	}
	if !hasCtest(dir) {
		t.Error("expected true when ctest found and CTestTestfile.cmake exists")
	}
}

// TestHasCtestMockedNotOnPath verifies hasCtest when ctest not on PATH.
func TestHasCtestMockedNotOnPath(t *testing.T) {
	origLook := testLookPath
	defer func() { testLookPath = origLook }()

	testLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CTestTestfile.cmake"), []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasCtest(dir) {
		t.Error("expected false when ctest not on PATH")
	}
}

// TestDefaultTestCmdRunnerError verifies the default runner.
func TestDefaultTestCmdRunnerError(t *testing.T) {
	err := defaultTestCmdRunner("", "nonexistent-command-xyz-123")
	if err == nil {
		t.Error("expected error for nonexistent command")
	}
}

// TestDefaultTestCmdRunnerSuccess verifies the default runner with true.
func TestDefaultTestCmdRunnerSuccess(t *testing.T) {
	err := defaultTestCmdRunner("", "true")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}
