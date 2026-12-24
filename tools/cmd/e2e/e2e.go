// Package e2e implements the e2e subcommand, which runs end-to-end tests
// in test/e2e/ against built binaries in build/bin/.  It checks that build
// output exists, runs Go test files with the -tags e2e build tag, and
// passes the build directory path via the ZOMBIE_BUILD_DIR environment
// variable.
package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// CmdRunner executes an external command and returns any error.
type CmdRunner func(dir string, env []string, name string, args ...string) error

// defaultE2ECmdRunner is the production runner.
func defaultE2ECmdRunner(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// e2eCmdRunner is the runner used by e2e tests.
// Tests replace this with a mock.
var e2eCmdRunner CmdRunner = defaultE2ECmdRunner

// Run executes end-to-end tests.  root is the repository root directory.
func Run(root string) error {
	buildBinDir := filepath.Join(root, "build", "bin")
	e2eDir := filepath.Join(root, "test", "e2e")

	// Check that the build output exists.
	if err := checkBuildDir(buildBinDir); err != nil {
		return err
	}

	// Check that the e2e test directory exists.
	info, err := os.Stat(e2eDir)
	if err != nil || !info.IsDir() {
		fmt.Fprintln(os.Stderr, "e2e: warning: test/e2e/ directory not found, skipping")
		return nil
	}

	// Check if there are any Go test files.
	if !hasGoTestFiles(e2eDir) {
		fmt.Fprintln(os.Stdout, "e2e: no test files found in test/e2e/, nothing to run")
		return nil
	}

	fmt.Fprintln(os.Stdout, "e2e: running end-to-end tests")

	env := []string{"ZOMBIE_BUILD_DIR=" + buildBinDir}
	if err := e2eCmdRunner(root, env, "go", "test", "-v", "-tags", "e2e", "./test/e2e/..."); err != nil {
		return fmt.Errorf("e2e tests failed: %w", err)
	}

	fmt.Fprintln(os.Stdout, "e2e: all end-to-end tests passed")
	return nil
}

// checkBuildDir verifies that the build/bin directory exists and contains
// at least one file.
func checkBuildDir(buildBinDir string) error {
	info, err := os.Stat(buildBinDir)
	if err != nil {
		return fmt.Errorf("build output not found at %s — run 'go run ./tools build' first", buildBinDir)
	}
	if !info.IsDir() {
		return fmt.Errorf("build output path %s is not a directory", buildBinDir)
	}

	entries, err := os.ReadDir(buildBinDir)
	if err != nil {
		return fmt.Errorf("reading build directory: %w", err)
	}

	for _, e := range entries {
		if !e.IsDir() {
			return nil
		}
	}

	return fmt.Errorf("build output directory %s is empty — run 'go run ./tools build' first", buildBinDir)
}

// hasGoTestFiles checks whether the directory contains any Go test files.
func hasGoTestFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if len(name) > 8 && name[len(name)-8:] == "_test.go" {
			return true
		}
	}
	return false
}
