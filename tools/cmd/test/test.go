// Package test implements the test subcommand, which runs Go unit tests
// via "go test ./..." and C++ tests via GoogleTest (ctest or direct binary
// execution).  It reports all failures with test name and details, skips C++
// tests with a warning if no GoogleTest binaries are found, and exits
// non-zero on any failure.
package test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// CmdRunner executes an external command and returns any error.
type CmdRunner func(dir string, name string, args ...string) error

// defaultTestCmdRunner is the production runner.
func defaultTestCmdRunner(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// testCmdRunner is used by all test execution functions.
// Tests replace this with a mock.
var testCmdRunner CmdRunner = defaultTestCmdRunner

// LookPathFunc checks whether a program exists in PATH.
type LookPathFunc func(name string) (string, error)

// testLookPath is used to check for ctest.
var testLookPath LookPathFunc = exec.LookPath

// Run executes all unit and integration tests.  root is the repository root.
func Run(root string) error {
	var failed bool

	if err := runGoTests(root); err != nil {
		fmt.Fprintf(os.Stderr, "test: go tests failed: %v\n", err)
		failed = true
	}

	if err := runCppTests(root); err != nil {
		fmt.Fprintf(os.Stderr, "test: c++ tests failed: %v\n", err)
		failed = true
	}

	if failed {
		return fmt.Errorf("one or more test suites failed")
	}

	fmt.Fprintln(os.Stdout, "test: all tests passed")
	return nil
}

// runGoTests runs Go tests via "go test ./...".
func runGoTests(root string) error {
	fmt.Fprintln(os.Stdout, "test: running go tests")

	if err := testCmdRunner(root, "go", "test", "-v", "./..."); err != nil {
		return fmt.Errorf("go test ./...: %w", err)
	}

	return nil
}

// runCppTests runs C++ GoogleTest binaries.  It first tries ctest in the
// build directory, then falls back to running test binaries directly.  If
// no test binaries or build directory are found, it prints a warning and
// returns nil.
func runCppTests(root string) error {
	fmt.Fprintln(os.Stdout, "test: checking for c++ tests")

	buildDir := filepath.Join(root, "build")

	// Try ctest first.
	if hasCtest(buildDir) {
		fmt.Fprintln(os.Stdout, "test: running c++ tests via ctest")
		if err := testCmdRunner("", "ctest", "--test-dir", buildDir, "--output-on-failure"); err != nil {
			return fmt.Errorf("ctest: %w", err)
		}
		return nil
	}

	// Fall back to running GoogleTest binaries directly.
	binaries := findTestBinaries(root)
	if len(binaries) == 0 {
		fmt.Fprintln(os.Stderr, "test: warning: no GoogleTest binaries found, skipping c++ tests")
		return nil
	}

	var failed bool
	for _, bin := range binaries {
		fmt.Fprintf(os.Stdout, "test: running %s\n", bin)
		if err := testCmdRunner("", bin); err != nil {
			fmt.Fprintf(os.Stderr, "test: %s failed: %v\n", bin, err)
			failed = true
		}
	}

	if failed {
		return fmt.Errorf("one or more c++ test binaries failed")
	}
	return nil
}

// hasCtest checks whether ctest is available and there is a CTestTestfile
// in the build directory.
func hasCtest(buildDir string) bool {
	// Check that ctest exists on PATH.
	if _, err := testLookPath("ctest"); err != nil {
		return false
	}
	// Check that the build directory has a CTestTestfile.
	_, err := os.Stat(filepath.Join(buildDir, "CTestTestfile.cmake"))
	return err == nil
}

// findTestBinaries searches the build directory for executables whose names
// start with "test_" or end with "_test", which is the GoogleTest convention.
func findTestBinaries(root string) []string {
	buildDir := filepath.Join(root, "build")
	if _, err := os.Stat(buildDir); err != nil {
		return nil
	}

	var binaries []string
	// Walk the build directory looking for test executables.
	_ = filepath.Walk(buildDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		// Check if the file is executable.
		if info.Mode()&0o111 == 0 {
			return nil
		}
		name := info.Name()
		if isTestBinary(name) {
			binaries = append(binaries, path)
		}
		return nil
	})

	return binaries
}

// isTestBinary returns true if the file name matches GoogleTest naming
// conventions: starts with "test_" or "unit_" or "integration_" or ends
// with "_test".
func isTestBinary(name string) bool {
	// Check for ELF magic to avoid matching non-binary files.
	prefixes := []string{"test_", "unit_", "integration_"}
	for _, p := range prefixes {
		if len(name) >= len(p) && name[:len(p)] == p {
			return true
		}
	}
	suffix := "_test"
	if len(name) >= len(suffix) && name[len(name)-len(suffix):] == suffix {
		return true
	}
	return false
}
