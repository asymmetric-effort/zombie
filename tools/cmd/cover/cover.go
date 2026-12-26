// Package cover implements the cover subcommand, which runs Go tests with
// coverage profiling and C++ tests with gcov/llvm-cov coverage.  It fails
// if either Go or C++ coverage falls below the minimum threshold (98%).
package cover

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// CmdRunner executes an external command and returns stdout, stderr, and error.
type CmdRunner func(dir string, name string, args ...string) (stdout []byte, stderr []byte, err error)

// defaultCoverCmdRunner is the production runner.
func defaultCoverCmdRunner(dir string, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	err := cmd.Run()
	return stdoutBuf.Bytes(), stderrBuf.Bytes(), err
}

// coverCmdRunner is the runner used by all cover functions.
var coverCmdRunner CmdRunner = defaultCoverCmdRunner

// LookPathFunc checks whether a program exists in PATH.
type LookPathFunc func(name string) (string, error)

// coverLookPath checks for coverage tools.
var coverLookPath LookPathFunc = exec.LookPath

// minCoverage is the minimum acceptable coverage percentage.
const minCoverage = 98.0

// Run executes tests with coverage collection.  root is the repository root.
func Run(root string) error {
	var failed bool

	goCov, goTested, err := runGoCoverage(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cover: go coverage failed: %v\n", err)
		failed = true
	} else if goTested {
		fmt.Fprintf(os.Stdout, "cover: go coverage: %.1f%%\n", goCov)
		if goCov < minCoverage {
			fmt.Fprintf(os.Stderr, "cover: go coverage %.1f%% is below minimum %.1f%%\n", goCov, minCoverage)
			failed = true
		}
	} else {
		fmt.Fprintln(os.Stdout, "cover: go coverage: no packages with test files found")
	}

	cppCov, cppTested, err := runCppCoverage(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cover: c++ coverage failed: %v\n", err)
		failed = true
	} else if cppTested {
		fmt.Fprintf(os.Stdout, "cover: c++ coverage: %.1f%%\n", cppCov)
		if cppCov < minCoverage {
			fmt.Fprintf(os.Stderr, "cover: c++ coverage %.1f%% is below minimum %.1f%%\n", cppCov, minCoverage)
			failed = true
		}
	} else {
		fmt.Fprintln(os.Stdout, "cover: c++ coverage: skipped (no coverage tools or tests found)")
	}

	if failed {
		return fmt.Errorf("coverage requirements not met")
	}

	fmt.Fprintln(os.Stdout, "cover: all coverage requirements met")
	return nil
}

// runGoCoverage runs Go tests with coverage and returns the overall coverage
// percentage.  The second return value indicates whether any packages with
// test files were found.
func runGoCoverage(root string) (float64, bool, error) {
	fmt.Fprintln(os.Stdout, "cover: running go tests with coverage")

	// First, discover packages that have test files.
	pkgs, err := packagesWithTests(root)
	if err != nil {
		return 0, false, fmt.Errorf("listing packages: %w", err)
	}
	if len(pkgs) == 0 {
		return 0, false, nil
	}

	coverFile := filepath.Join(root, "build", "coverage.out")
	if err := os.MkdirAll(filepath.Join(root, "build"), 0o755); err != nil {
		return 0, false, fmt.Errorf("creating build directory: %w", err)
	}

	args := []string{"test", "-coverprofile=" + coverFile, "-covermode=atomic"}
	args = append(args, pkgs...)

	stdout, stderr, err := coverCmdRunner(root, "go", args...)
	if err != nil {
		return 0, true, fmt.Errorf("go test with coverage: %w\n%s%s", err, stdout, stderr)
	}

	// Parse coverage percentage from the profile.
	pct, err := parseCoverageProfile(coverFile)
	if err != nil {
		return 0, true, fmt.Errorf("parsing coverage: %w", err)
	}

	return pct, true, nil
}

// packagesWithTests returns a list of Go packages in the repository that
// contain at least one _test.go file.
func packagesWithTests(root string) ([]string, error) {
	stdout, _, err := coverCmdRunner(root, "go", "list", "./...")
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}

	var pkgs []string
	scanner := bufio.NewScanner(bytes.NewReader(stdout))
	for scanner.Scan() {
		pkg := strings.TrimSpace(scanner.Text())
		if pkg == "" {
			continue
		}
		if packageHasTests(root, pkg) {
			pkgs = append(pkgs, pkg)
		}
	}
	return pkgs, scanner.Err()
}

// packageHasTests checks whether a Go package directory contains test files.
func packageHasTests(root, pkg string) bool {
	// Convert package path to directory.  The module path is in go.mod.
	modPath := readModulePath(root)
	if modPath == "" {
		return false
	}
	if !strings.HasPrefix(pkg, modPath) {
		return false
	}
	rel := strings.TrimPrefix(pkg, modPath)
	rel = strings.TrimPrefix(rel, "/")
	dir := filepath.Join(root, rel)

	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, "_test.go") {
			return true
		}
	}
	return false
}

// readModulePath reads the module path from go.mod.
func readModulePath(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return ""
}

// parseCoverageProfile reads a Go coverage profile and computes the overall
// coverage percentage as (covered statements / total statements * 100).
func parseCoverageProfile(path string) (float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	var totalStmts, coveredStmts int
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		// Skip the mode line.
		if strings.HasPrefix(line, "mode:") {
			continue
		}
		// Format: file:startLine.startCol,endLine.endCol numStatements count
		parts := strings.Fields(line)
		if len(parts) != 3 {
			continue
		}
		stmts, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		count, err := strconv.Atoi(parts[2])
		if err != nil {
			continue
		}
		totalStmts += stmts
		if count > 0 {
			coveredStmts += stmts
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}

	if totalStmts == 0 {
		return 0, nil
	}

	return float64(coveredStmts) / float64(totalStmts) * 100, nil
}

// runCppCoverage runs C++ tests with coverage if gcov or llvm-cov is
// available.  Returns the coverage percentage, whether coverage was
// actually measured, and any error.
func runCppCoverage(root string) (float64, bool, error) {
	fmt.Fprintln(os.Stdout, "cover: checking for c++ coverage tools")

	// Check for gcov or llvm-cov.
	gcovPath, _ := coverLookPath("gcov")
	llvmCovPath, _ := coverLookPath("llvm-cov")

	if gcovPath == "" && llvmCovPath == "" {
		fmt.Fprintln(os.Stderr, "cover: warning: neither gcov nor llvm-cov found, skipping c++ coverage")
		return 0, false, nil
	}

	// Check if there are C++ test sources.
	testDir := filepath.Join(root, "libcoffin", "test")
	if !hasTestSources(testDir) {
		fmt.Fprintln(os.Stderr, "cover: warning: no c++ test sources found, skipping c++ coverage")
		return 0, false, nil
	}

	buildDir := filepath.Join(root, "build")

	// Check if a coverage build exists (built with --coverage flags).
	if !hasCoverageBuild(buildDir) {
		fmt.Fprintln(os.Stderr, "cover: warning: no c++ coverage build found, skipping c++ coverage")
		fmt.Fprintln(os.Stderr, "cover: hint: build libcoffin with -DCMAKE_CXX_FLAGS=\"--coverage\" for coverage data")
		return 0, false, nil
	}

	// Run tests and collect coverage.
	if gcovPath != "" {
		pct, err := collectGcovCoverage(buildDir, gcovPath)
		if err != nil {
			return 0, true, err
		}
		return pct, true, nil
	}

	pct, err := collectLlvmCovCoverage(buildDir, llvmCovPath)
	if err != nil {
		return 0, true, err
	}
	return pct, true, nil
}

// hasTestSources checks whether the given directory or any of its
// subdirectories contain C++ test files.
func hasTestSources(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}

	found := false
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, ".cpp") || strings.HasSuffix(name, ".cc") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// hasCoverageBuild checks whether the build directory contains .gcno files,
// which indicates the code was compiled with coverage instrumentation.
func hasCoverageBuild(buildDir string) bool {
	found := false
	_ = filepath.Walk(buildDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".gcno") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// collectGcovCoverage runs gcov on .gcda files and parses the output to
// compute an overall coverage percentage.
func collectGcovCoverage(buildDir, gcovPath string) (float64, error) {
	// Find all .gcda files.
	var gcdaFiles []string
	_ = filepath.Walk(buildDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".gcda") {
			gcdaFiles = append(gcdaFiles, path)
		}
		return nil
	})

	if len(gcdaFiles) == 0 {
		return 0, fmt.Errorf("no .gcda coverage data files found")
	}

	var totalLines, coveredLines int
	for _, gcdaFile := range gcdaFiles {
		stdout, _, err := coverCmdRunner(buildDir, gcovPath, "-n", gcdaFile)
		if err != nil {
			continue
		}

		// Parse gcov summary output for line coverage.
		t, c := parseGcovOutput(string(stdout))
		totalLines += t
		coveredLines += c
	}

	if totalLines == 0 {
		return 0, nil
	}

	return float64(coveredLines) / float64(totalLines) * 100, nil
}

// parseGcovOutput extracts total and covered line counts from gcov output.
// gcov prints lines like "Lines executed:85.00% of 200".
func parseGcovOutput(output string) (total, covered int) {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Lines executed:") {
			continue
		}
		// Format: "Lines executed:XX.XX% of NNN"
		line = strings.TrimPrefix(line, "Lines executed:")
		parts := strings.Split(line, "% of ")
		if len(parts) != 2 {
			continue
		}
		pctStr := strings.TrimSpace(parts[0])
		totalStr := strings.TrimSpace(parts[1])

		pct, err := strconv.ParseFloat(pctStr, 64)
		if err != nil {
			continue
		}
		t, err := strconv.Atoi(totalStr)
		if err != nil {
			continue
		}

		total += t
		covered += int(pct / 100 * float64(t))
	}
	return total, covered
}

// collectLlvmCovCoverage runs llvm-cov to collect coverage from profraw
// data and parses the summary.
func collectLlvmCovCoverage(buildDir, llvmCovPath string) (float64, error) {
	// Find profraw files.
	var profFiles []string
	_ = filepath.Walk(buildDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".profraw") {
			profFiles = append(profFiles, path)
		}
		return nil
	})

	if len(profFiles) == 0 {
		return 0, fmt.Errorf("no .profraw coverage data files found")
	}

	// Merge profiles.
	profData := filepath.Join(buildDir, "coverage.profdata")
	mergeArgs := []string{"profdata", "merge", "-sparse", "-o", profData}
	mergeArgs = append(mergeArgs, profFiles...)

	_, _, err := coverCmdRunner("", "llvm-profdata", mergeArgs...)
	if err != nil {
		return 0, fmt.Errorf("llvm-profdata merge: %w", err)
	}

	// Find test binaries to use as objects.
	var testBins []string
	_ = filepath.Walk(buildDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if info.Mode()&0o111 != 0 {
			name := info.Name()
			if strings.HasPrefix(name, "test_") || strings.HasPrefix(name, "unit_") ||
				strings.HasPrefix(name, "integration_") || strings.HasSuffix(name, "_test") {
				testBins = append(testBins, path)
			}
		}
		return nil
	})

	if len(testBins) == 0 {
		return 0, fmt.Errorf("no test binaries found for llvm-cov")
	}

	// Run llvm-cov report.
	reportArgs := []string{"report", testBins[0], "-instr-profile=" + profData}
	for _, bin := range testBins[1:] {
		reportArgs = append(reportArgs, "-object", bin)
	}

	stdout, _, err := coverCmdRunner("", llvmCovPath, reportArgs...)
	if err != nil {
		return 0, fmt.Errorf("llvm-cov report: %w", err)
	}

	// Parse the TOTAL line from llvm-cov report.
	return parseLlvmCovReport(string(stdout)), nil
}

// parseLlvmCovReport extracts the region coverage percentage from the TOTAL
// line of llvm-cov report output.
func parseLlvmCovReport(output string) float64 {
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, "TOTAL") {
			continue
		}
		// The TOTAL line has columns with percentages.  Look for a percentage.
		fields := strings.Fields(line)
		for _, f := range fields {
			if strings.HasSuffix(f, "%") {
				pctStr := strings.TrimSuffix(f, "%")
				pct, err := strconv.ParseFloat(pctStr, 64)
				if err == nil {
					return pct
				}
			}
		}
	}
	return 0
}
