package cover

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestParseCoverageProfileScannerError verifies parseCoverageProfile handles
// scanner errors (e.g. from a file descriptor that is forcefully closed or
// returns errors during reading). We simulate this using a FIFO-like setup.
// Since this is OS-level, we instead test with an extremely long line.
func TestParseCoverageProfileLongLine(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "cover.out")

	// Create a profile with a very long line that exceeds the default
	// scanner buffer (64 KB). This triggers scanner.Err().
	f, err := os.Create(profile)
	if err != nil {
		t.Fatal(err)
	}
	// Write mode header.
	_, _ = f.WriteString("mode: set\n")
	// Write an extremely long line.
	for i := 0; i < 100000; i++ {
		_, _ = f.WriteString("x")
	}
	_, _ = f.WriteString("\n")
	f.Close()

	_, err = parseCoverageProfile(profile)
	if err == nil {
		t.Error("expected error for extremely long line in coverage profile")
	}
}

// TestCollectGcovCoverageWalkError verifies collectGcovCoverage handles Walk errors.
func TestCollectGcovCoverageWalkError(t *testing.T) {
	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a .gcda file inside a readable dir, plus an unreadable subdir.
	gcdaDir := filepath.Join(buildDir, "gcov")
	if err := os.MkdirAll(gcdaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gcdaDir, "test.gcda"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create an unreadable subdirectory to trigger Walk error.
	unreadable := filepath.Join(buildDir, "unreadable")
	if err := os.MkdirAll(unreadable, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(unreadable, 0o755)

	// Override the cmd runner so gcov command succeeds with known output.
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()
	coverCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		return []byte("Lines executed:50.00% of 100\n"), nil, nil
	}

	_, err := collectGcovCoverage(buildDir, "gcov")
	// Should succeed (walk error is ignored, .gcda found in readable dir).
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestCollectLlvmCovCoverageWalkError verifies collectLlvmCovCoverage handles Walk errors.
func TestCollectLlvmCovCoverageWalkError(t *testing.T) {
	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a .profraw file.
	if err := os.WriteFile(filepath.Join(buildDir, "test.profraw"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a test binary so the second Walk finds it.
	if err := os.WriteFile(filepath.Join(buildDir, "test_foo"), []byte("#!/bin/true"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create an unreadable subdirectory.
	unreadable := filepath.Join(buildDir, "unreadable")
	if err := os.MkdirAll(unreadable, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(unreadable, 0o755)

	// Override cmd runner to simulate llvm tools.
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()
	callCount := 0
	coverCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		callCount++
		if callCount == 1 {
			// llvm-profdata merge
			return nil, nil, nil
		}
		// llvm-cov report
		return []byte("TOTAL 100 50 50.00%\n"), nil, nil
	}

	_, err := collectLlvmCovCoverage(buildDir, "llvm-cov")
	// Should succeed even with Walk error.
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunCppCoverageGcovError verifies the error branch in runCppCoverage
// when collectGcovCoverage fails.
func TestRunCppCoverageGcovError100(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")

	// Set up test sources.
	testDir := filepath.Join(root, "libcoffin", "test")
	if err := os.MkdirAll(testDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "test_foo.cpp"), []byte("// test"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Set up coverage build with .gcno file so hasCoverageBuild returns true.
	buildDir := filepath.Join(root, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test.gcno"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	// Override lookPath to find only gcov.
	origLook := coverLookPath
	defer func() { coverLookPath = origLook }()
	coverLookPath = func(name string) (string, error) {
		if name == "gcov" {
			return "/usr/bin/gcov", nil
		}
		return "", fmt.Errorf("not found")
	}

	// collectGcovCoverage will fail because there are no .gcda files.
	_, measured, err := runCppCoverage(root)
	if !measured {
		t.Error("expected measured=true")
	}
	if err == nil {
		t.Error("expected error from missing .gcda files")
	}
}

// TestRunCppCoverageLlvmCovError verifies the error branch when only llvm-cov
// is available but collection fails.
func TestRunCppCoverageLlvmCovError(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")

	// Set up test sources.
	testDir := filepath.Join(root, "libcoffin", "test")
	if err := os.MkdirAll(testDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "test_foo.cpp"), []byte("// test"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Set up coverage build with .gcno file so hasCoverageBuild returns true.
	buildDir := filepath.Join(root, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test.gcno"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}

	// Override lookPath to find only llvm-cov.
	origLook := coverLookPath
	defer func() { coverLookPath = origLook }()
	coverLookPath = func(name string) (string, error) {
		if name == "llvm-cov" {
			return "/usr/bin/llvm-cov", nil
		}
		return "", fmt.Errorf("not found")
	}

	// collectLlvmCovCoverage will fail because there are no .profraw files.
	_, measured, err := runCppCoverage(root)
	if !measured {
		t.Error("expected measured=true")
	}
	if err == nil {
		t.Error("expected error from missing .profraw files")
	}
}
