// Package lint implements the lint subcommand, which discovers files in the
// repository and dispatches each to the appropriate checker.  It collects
// every failure and reports them all before returning a non-zero exit code.
package lint

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Failure describes a single lint violation.
type Failure struct {
	// File is the path relative to the repository root.
	File string
	// Line is the 1-based line number, or 0 when unknown.
	Line int
	// Message describes the violation.
	Message string
}

// String formats the failure for human consumption.
func (f Failure) String() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Message)
	}
	return fmt.Sprintf("%s: %s", f.File, f.Message)
}

// Checker is a function that inspects a set of files and returns any
// failures it finds.  root is the repository root directory.
type Checker func(root string, files []string) []Failure

// checkerEntry pairs a human-readable name with a Checker.
type checkerEntry struct {
	name    string
	checker Checker
}

// checkers is the ordered list of all registered checkers.
var checkers []checkerEntry

// registerChecker adds a checker to the global list.
func registerChecker(name string, c Checker) {
	checkers = append(checkers, checkerEntry{name: name, checker: c})
}

// Run discovers every tracked file in root and runs all registered
// checkers.  It prints every failure to stderr and returns an error when
// any failures are found.
func Run(root string) error {
	files, err := discoverFiles(root)
	if err != nil {
		return fmt.Errorf("discovering files: %w", err)
	}

	var failures []Failure
	for _, entry := range checkers {
		ff := entry.checker(root, files)
		failures = append(failures, ff...)
	}

	if len(failures) == 0 {
		fmt.Fprintln(os.Stdout, "lint: all checks passed")
		return nil
	}

	for _, f := range failures {
		fmt.Fprintln(os.Stderr, f)
	}
	return fmt.Errorf("lint: %d failure(s)", len(failures))
}

// discoverFiles walks root and returns every regular file path relative to
// root.  It skips the .git directory and .gitkeep files.
func discoverFiles(root string) ([]string, error) {
	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		// Skip .git directory.
		if info.IsDir() && rel == ".git" {
			return filepath.SkipDir
		}
		// Skip .claude directory (worktrees, session data).
		if info.IsDir() && rel == ".claude" {
			return filepath.SkipDir
		}
		// Skip build directory (generated output).
		if info.IsDir() && rel == "build" {
			return filepath.SkipDir
		}
		// Skip directories themselves.
		if info.IsDir() {
			return nil
		}
		// Skip .gitkeep files.
		if info.Name() == ".gitkeep" {
			return nil
		}
		files = append(files, rel)
		return nil
	})
	return files, err
}

// isBinaryFile returns true if the file appears to contain binary data.
// It reads the first 512 bytes and checks for NUL bytes.
func isBinaryFile(root, rel string) bool {
	f, err := os.Open(filepath.Join(root, rel))
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	for i := 0; i < n; i++ {
		if buf[i] == 0 {
			return true
		}
	}
	return false
}

// hasExtension returns true when the file has one of the given extensions
// (with leading dot, e.g. ".go").
func hasExtension(path string, exts ...string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range exts {
		if ext == e {
			return true
		}
	}
	return false
}
