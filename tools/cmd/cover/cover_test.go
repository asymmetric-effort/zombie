package cover

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseCoverageProfile verifies parsing of Go coverage profiles.
func TestParseCoverageProfile(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "coverage.out")

	content := `mode: atomic
github.com/example/pkg/file.go:10.20,12.2 1 1
github.com/example/pkg/file.go:14.20,16.2 1 0
github.com/example/pkg/file.go:18.20,20.2 2 1
`
	if err := os.WriteFile(profile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	pct, err := parseCoverageProfile(profile)
	if err != nil {
		t.Fatal(err)
	}

	// Total stmts: 1 + 1 + 2 = 4; covered: 1 + 0 + 2 = 3; pct = 75%
	if pct != 75.0 {
		t.Errorf("coverage = %.1f%%, want 75.0%%", pct)
	}
}

// TestParseCoverageProfileEmpty verifies 0% for empty profile.
func TestParseCoverageProfileEmpty(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "empty.out")
	if err := os.WriteFile(profile, []byte("mode: atomic\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	pct, err := parseCoverageProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	if pct != 0 {
		t.Errorf("coverage = %.1f%%, want 0.0%%", pct)
	}
}

// TestParseCoverageProfileMissingFile verifies error for missing file.
func TestParseCoverageProfileMissingFile(t *testing.T) {
	_, err := parseCoverageProfile("/nonexistent/coverage.out")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

// TestParseCoverageProfileMalformed verifies graceful handling of malformed lines.
func TestParseCoverageProfileMalformed(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "bad.out")
	content := `mode: atomic
not a valid line
also invalid
github.com/example/pkg/file.go:10.20,12.2 1 1
`
	if err := os.WriteFile(profile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	pct, err := parseCoverageProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	// Only 1 valid line: 1 stmt, 1 covered = 100%
	if pct != 100.0 {
		t.Errorf("coverage = %.1f%%, want 100.0%%", pct)
	}
}

// TestParseCoverageProfileBadStatements verifies handling of non-numeric statements.
func TestParseCoverageProfileBadStatements(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "badstmt.out")
	content := `mode: atomic
github.com/example/pkg/file.go:10.20,12.2 abc 1
github.com/example/pkg/file.go:14.20,16.2 1 xyz
`
	if err := os.WriteFile(profile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	pct, err := parseCoverageProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	// Both lines are skipped due to parsing errors.
	if pct != 0 {
		t.Errorf("coverage = %.1f%%, want 0.0%%", pct)
	}
}

// TestParseGcovOutput verifies gcov output parsing.
func TestParseGcovOutput(t *testing.T) {
	output := `File 'src/main.cpp'
Lines executed:85.00% of 200
Creating 'main.cpp.gcov'

File 'src/util.cpp'
Lines executed:90.00% of 100
Creating 'util.cpp.gcov'
`
	total, covered := parseGcovOutput(output)
	if total != 300 {
		t.Errorf("total = %d, want 300", total)
	}
	if covered != 260 {
		t.Errorf("covered = %d, want 260", covered)
	}
}

// TestParseGcovOutputEmpty verifies empty output.
func TestParseGcovOutputEmpty(t *testing.T) {
	total, covered := parseGcovOutput("")
	if total != 0 || covered != 0 {
		t.Errorf("total=%d, covered=%d, want 0, 0", total, covered)
	}
}

// TestParseGcovOutputMalformed verifies malformed lines are skipped.
func TestParseGcovOutputMalformed(t *testing.T) {
	output := `Lines executed:bad% of data
Lines executed:50.00% of abc
Lines executed:50.00% of 100
`
	total, covered := parseGcovOutput(output)
	if total != 100 {
		t.Errorf("total = %d, want 100", total)
	}
	if covered != 50 {
		t.Errorf("covered = %d, want 50", covered)
	}
}

// TestParseGcovOutputBadFormat verifies wrong format is skipped.
func TestParseGcovOutputBadFormat(t *testing.T) {
	output := "Lines executed:no percent sign here\n"
	total, covered := parseGcovOutput(output)
	if total != 0 || covered != 0 {
		t.Errorf("total=%d, covered=%d", total, covered)
	}
}

// TestParseLlvmCovReport verifies llvm-cov report parsing.
func TestParseLlvmCovReport(t *testing.T) {
	output := `Filename   Regions  Missed  Cover  Lines  Missed  Cover
src/main.cpp  10       1    90.0%    50       5   90.0%
TOTAL         20       2    90.0%   100      10   90.0%
`
	pct := parseLlvmCovReport(output)
	if pct != 90.0 {
		t.Errorf("coverage = %.1f%%, want 90.0%%", pct)
	}
}

// TestParseLlvmCovReportNoTotal verifies 0 when TOTAL line is missing.
func TestParseLlvmCovReportNoTotal(t *testing.T) {
	output := "some random output\n"
	pct := parseLlvmCovReport(output)
	if pct != 0 {
		t.Errorf("coverage = %.1f%%, want 0.0%%", pct)
	}
}

// TestParseLlvmCovReportBadPercent verifies handling of bad percentage.
func TestParseLlvmCovReportBadPercent(t *testing.T) {
	output := "TOTAL 100 10 bad%\n"
	pct := parseLlvmCovReport(output)
	if pct != 0 {
		t.Errorf("coverage = %.1f%%, want 0.0%%", pct)
	}
}

// TestHasTestSourcesRecursive verifies recursive search for test sources.
func TestHasTestSourcesRecursive(t *testing.T) {
	dir := t.TempDir()

	// No test sources.
	if hasTestSources(dir) {
		t.Error("expected false for empty directory")
	}

	// Test source in a subdirectory.
	subDir := filepath.Join(dir, "subdir", "nested")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "test_main.cpp"), []byte("// test"), 0o600); err != nil {
		t.Fatal(err)
	}

	if !hasTestSources(dir) {
		t.Error("expected true for directory with nested .cpp file")
	}
}

// TestHasTestSourcesCcFile verifies .cc file detection.
func TestHasTestSourcesCcFile(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "deep")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "test.cc"), []byte("// test"), 0o600); err != nil {
		t.Fatal(err)
	}

	if !hasTestSources(dir) {
		t.Error("expected true for .cc file in subdirectory")
	}
}

// TestHasTestSourcesMissingDir verifies false for nonexistent directory.
func TestHasTestSourcesMissingDir(t *testing.T) {
	if hasTestSources("/nonexistent/dir") {
		t.Error("expected false for nonexistent directory")
	}
}

// TestHasTestSourcesNotDir verifies false when path is a file.
func TestHasTestSourcesNotDir(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(f, []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasTestSources(f) {
		t.Error("expected false for file path")
	}
}

// TestHasTestSourcesNoMatchingFiles verifies false for non-C++ files.
func TestHasTestSourcesNoMatchingFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.py"), []byte("# test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasTestSources(dir) {
		t.Error("expected false for .py file")
	}
}

// TestHasTestSourcesDirectChild verifies detection of test sources as direct children.
func TestHasTestSourcesDirectChild(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.cpp"), []byte("// test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasTestSources(dir) {
		t.Error("expected true for direct child .cpp file")
	}
}

// TestReadModulePath verifies go.mod module path extraction.
func TestReadModulePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/test/example\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	path := readModulePath(dir)
	if path != "github.com/test/example" {
		t.Errorf("module path = %q, want %q", path, "github.com/test/example")
	}
}

// TestReadModulePathMissing verifies empty string for missing go.mod.
func TestReadModulePathMissing(t *testing.T) {
	dir := t.TempDir()
	path := readModulePath(dir)
	if path != "" {
		t.Errorf("expected empty, got %q", path)
	}
}

// TestReadModulePathNoModule verifies empty string when module line is missing.
func TestReadModulePathNoModule(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("go 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := readModulePath(dir)
	if path != "" {
		t.Errorf("expected empty, got %q", path)
	}
}

// TestMinCoverage verifies the threshold constant.
func TestMinCoverage(t *testing.T) {
	if minCoverage != 98.0 {
		t.Errorf("minCoverage = %.1f, want 98.0", minCoverage)
	}
}

// TestHasCoverageBuildNoDir verifies false for nonexistent build dir.
func TestHasCoverageBuildNoDir(t *testing.T) {
	if hasCoverageBuild("/nonexistent/build") {
		t.Error("expected false for nonexistent dir")
	}
}

// TestHasCoverageBuildWithGcno verifies detection of .gcno files.
func TestHasCoverageBuildWithGcno(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "CMakeFiles")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "main.gcno"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if !hasCoverageBuild(dir) {
		t.Error("expected true when .gcno file exists")
	}
}

// TestHasCoverageBuildNoGcno verifies false when no .gcno files.
func TestHasCoverageBuildNoGcno(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if hasCoverageBuild(dir) {
		t.Error("expected false when no .gcno files")
	}
}

// TestPackageHasTestsTrue verifies detection of test files.
func TestPackageHasTestsTrue(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pkgDir := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "foo_test.go"), []byte("package pkg"), 0o600); err != nil {
		t.Fatal(err)
	}

	if !packageHasTests(dir, "example.com/test/pkg") {
		t.Error("expected true for package with test files")
	}
}

// TestPackageHasTestsFalse verifies false when no test files.
func TestPackageHasTestsFalse(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pkgDir := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "foo.go"), []byte("package pkg"), 0o600); err != nil {
		t.Fatal(err)
	}

	if packageHasTests(dir, "example.com/test/pkg") {
		t.Error("expected false for package without test files")
	}
}

// TestPackageHasTestsWrongModule verifies false for wrong module path.
func TestPackageHasTestsWrongModule(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if packageHasTests(dir, "other.com/pkg") {
		t.Error("expected false for wrong module prefix")
	}
}

// TestPackageHasTestsNoGoMod verifies false when go.mod is missing.
func TestPackageHasTestsNoGoMod(t *testing.T) {
	dir := t.TempDir()
	if packageHasTests(dir, "example.com/test") {
		t.Error("expected false without go.mod")
	}
}

// TestPackageHasTestsMissingDir verifies false when package dir is missing.
func TestPackageHasTestsMissingDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if packageHasTests(dir, "example.com/test/nonexistent") {
		t.Error("expected false for missing package directory")
	}
}

// TestPackageHasTestsRootPackage verifies detection for root package.
func TestPackageHasTestsRootPackage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}

	if !packageHasTests(dir, "example.com/test") {
		t.Error("expected true for root package with test files")
	}
}

// TestPackageHasTestsWithSubdir verifies that subdirectories are ignored.
func TestPackageHasTestsWithSubdir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pkgDir := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pkgDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	if packageHasTests(dir, "example.com/test/pkg") {
		t.Error("expected false with only subdirectory, no test files")
	}
}

// --- Mock-based tests ---

// TestRunGoCoverageMockedNoPackages verifies no packages case.
func TestRunGoCoverageMockedNoPackages(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	coverCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		// go list returns empty.
		return []byte(""), nil, nil
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, tested, err := runGoCoverage(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tested {
		t.Error("expected tested=false when no packages have tests")
	}
}

// TestRunGoCoverageMockedGoListError verifies go list error.
func TestRunGoCoverageMockedGoListError(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	coverCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		return nil, nil, fmt.Errorf("go list failed")
	}

	dir := t.TempDir()
	_, _, err := runGoCoverage(dir)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunGoCoverageMockedSuccess verifies successful Go coverage.
func TestRunGoCoverageMockedSuccess(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		callNum++
		if callNum == 1 {
			// go list
			return []byte("example.com/test\n"), nil, nil
		}
		// go test - create coverage file
		coverFile := filepath.Join(dir, "build", "coverage.out")
		content := `mode: atomic
example.com/test/file.go:1.1,2.2 10 10
`
		os.WriteFile(coverFile, []byte(content), 0o600)
		return nil, nil, nil
	}

	pct, tested, err := runGoCoverage(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !tested {
		t.Error("expected tested=true")
	}
	if pct != 100.0 {
		t.Errorf("coverage = %.1f%%, want 100.0%%", pct)
	}
}

// TestRunGoCoverageMockedTestError verifies go test failure.
func TestRunGoCoverageMockedTestError(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		callNum++
		if callNum == 1 {
			return []byte("example.com/test\n"), nil, nil
		}
		return nil, nil, fmt.Errorf("test failed")
	}

	_, tested, err := runGoCoverage(dir)
	if err == nil {
		t.Error("expected error")
	}
	if !tested {
		t.Error("expected tested=true")
	}
}

// TestRunGoCoverageMkdirError verifies build dir creation failure.
func TestRunGoCoverageMkdirError(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	// Create a temp dir with go.mod and test file, but put a file where build/ should be.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Block build directory creation by placing a file at that path.
	if err := os.WriteFile(filepath.Join(dir, "build"), []byte("block"), 0o600); err != nil {
		t.Fatal(err)
	}

	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		return []byte("example.com/test\n"), nil, nil
	}

	_, _, err := runGoCoverage(dir)
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "creating build directory") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestPackagesWithTestsMocked verifies package discovery.
func TestPackagesWithTestsMocked(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pkgDir := filepath.Join(dir, "pkg")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "foo_test.go"), []byte("package pkg"), 0o600); err != nil {
		t.Fatal(err)
	}

	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		return []byte("example.com/test\nexample.com/test/pkg\n"), nil, nil
	}

	pkgs, err := packagesWithTests(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("expected 1 package, got %d: %v", len(pkgs), pkgs)
	}
	if pkgs[0] != "example.com/test/pkg" {
		t.Errorf("package = %q", pkgs[0])
	}
}

// TestRunCppCoverageNoTools verifies skip when no coverage tools.
func TestRunCppCoverageNoTools(t *testing.T) {
	origLook := coverLookPath
	defer func() { coverLookPath = origLook }()

	coverLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	_, tested, err := runCppCoverage(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tested {
		t.Error("expected tested=false")
	}
}

// TestRunCppCoverageNoTestSources verifies skip when no test sources.
func TestRunCppCoverageNoTestSources(t *testing.T) {
	origLook := coverLookPath
	defer func() { coverLookPath = origLook }()

	coverLookPath = func(name string) (string, error) {
		if name == "gcov" {
			return "/usr/bin/gcov", nil
		}
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	_, tested, err := runCppCoverage(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tested {
		t.Error("expected tested=false (no test sources)")
	}
}

// TestRunCppCoverageNoCoverageBuild verifies skip when no coverage build.
func TestRunCppCoverageNoCoverageBuild(t *testing.T) {
	origLook := coverLookPath
	defer func() { coverLookPath = origLook }()

	coverLookPath = func(name string) (string, error) {
		if name == "gcov" {
			return "/usr/bin/gcov", nil
		}
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	testDir := filepath.Join(dir, "libcoffin", "test")
	if err := os.MkdirAll(testDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "test.cpp"), []byte("// test"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, tested, err := runCppCoverage(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tested {
		t.Error("expected tested=false (no coverage build)")
	}
}

// TestRunCppCoverageGcov verifies gcov path.
func TestRunCppCoverageGcov(t *testing.T) {
	origLook := coverLookPath
	origRunner := coverCmdRunner
	defer func() {
		coverLookPath = origLook
		coverCmdRunner = origRunner
	}()

	coverLookPath = func(name string) (string, error) {
		if name == "gcov" {
			return "/usr/bin/gcov", nil
		}
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	testDir := filepath.Join(dir, "libcoffin", "test")
	if err := os.MkdirAll(testDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "test.cpp"), []byte("// test"), 0o600); err != nil {
		t.Fatal(err)
	}
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test.gcno"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test.gcda"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		return []byte("Lines executed:95.00% of 200\n"), nil, nil
	}

	pct, tested, err := runCppCoverage(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !tested {
		t.Error("expected tested=true")
	}
	if pct != 95.0 {
		t.Errorf("coverage = %.1f%%, want 95.0%%", pct)
	}
}

// TestRunCppCoverageLlvmCov verifies llvm-cov path.
func TestRunCppCoverageLlvmCov(t *testing.T) {
	origLook := coverLookPath
	origRunner := coverCmdRunner
	defer func() {
		coverLookPath = origLook
		coverCmdRunner = origRunner
	}()

	coverLookPath = func(name string) (string, error) {
		if name == "llvm-cov" {
			return "/usr/bin/llvm-cov", nil
		}
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	testDir := filepath.Join(dir, "libcoffin", "test")
	if err := os.MkdirAll(testDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "test.cpp"), []byte("// test"), 0o600); err != nil {
		t.Fatal(err)
	}
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test.gcno"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test.profraw"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test_foo"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		callNum++
		if callNum == 1 {
			// llvm-profdata merge
			return nil, nil, nil
		}
		// llvm-cov report
		return []byte("TOTAL 100 10 90.0%\n"), nil, nil
	}

	pct, tested, err := runCppCoverage(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !tested {
		t.Error("expected tested=true")
	}
	if pct != 90.0 {
		t.Errorf("coverage = %.1f%%, want 90.0%%", pct)
	}
}

// TestCollectGcovCoverageNoGcda verifies error when no .gcda files.
func TestCollectGcovCoverageNoGcda(t *testing.T) {
	dir := t.TempDir()
	_, err := collectGcovCoverage(dir, "/usr/bin/gcov")
	if err == nil {
		t.Error("expected error for no .gcda files")
	}
}

// TestCollectGcovCoverageRunnerError verifies graceful handling of gcov errors.
func TestCollectGcovCoverageRunnerError(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.gcda"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		return nil, nil, fmt.Errorf("gcov failed")
	}

	pct, err := collectGcovCoverage(dir, "/usr/bin/gcov")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// All gcov runs failed, so totalLines = 0, pct = 0.
	if pct != 0 {
		t.Errorf("coverage = %.1f%%, want 0.0%%", pct)
	}
}

// TestCollectLlvmCovCoverageNoProfraw verifies error when no .profraw files.
func TestCollectLlvmCovCoverageNoProfraw(t *testing.T) {
	dir := t.TempDir()
	_, err := collectLlvmCovCoverage(dir, "/usr/bin/llvm-cov")
	if err == nil {
		t.Error("expected error for no .profraw files")
	}
}

// TestCollectLlvmCovCoverageMergeError verifies error on profdata merge failure.
func TestCollectLlvmCovCoverageMergeError(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.profraw"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		return nil, nil, fmt.Errorf("merge failed")
	}

	_, err := collectLlvmCovCoverage(dir, "/usr/bin/llvm-cov")
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "llvm-profdata merge") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestCollectLlvmCovCoverageNoTestBins verifies error when no test binaries.
func TestCollectLlvmCovCoverageNoTestBins(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.profraw"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		return nil, nil, nil
	}

	_, err := collectLlvmCovCoverage(dir, "/usr/bin/llvm-cov")
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "no test binaries") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestCollectLlvmCovCoverageReportError verifies error on report failure.
func TestCollectLlvmCovCoverageReportError(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.profraw"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_foo"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		callNum++
		if callNum == 1 {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("report failed")
	}

	_, err := collectLlvmCovCoverage(dir, "/usr/bin/llvm-cov")
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "llvm-cov report") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestCollectLlvmCovCoverageMultipleBins verifies multiple test binaries.
func TestCollectLlvmCovCoverageMultipleBins(t *testing.T) {
	orig := coverCmdRunner
	defer func() { coverCmdRunner = orig }()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.profraw"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_foo"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unit_bar"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		callNum++
		if callNum == 1 {
			return nil, nil, nil
		}
		return []byte("TOTAL 100 10 85.0%\n"), nil, nil
	}

	pct, err := collectLlvmCovCoverage(dir, "/usr/bin/llvm-cov")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pct != 85.0 {
		t.Errorf("coverage = %.1f%%, want 85.0%%", pct)
	}
}

// TestRunMockedAllPass verifies Run when all coverage passes.
func TestRunMockedAllPass(t *testing.T) {
	origRunner := coverCmdRunner
	origLook := coverLookPath
	defer func() {
		coverCmdRunner = origRunner
		coverLookPath = origLook
	}()

	coverLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		callNum++
		if callNum == 1 {
			return []byte("example.com/test\n"), nil, nil
		}
		coverFile := filepath.Join(dir, "build", "coverage.out")
		content := `mode: atomic
example.com/test/file.go:1.1,2.2 100 100
`
		os.WriteFile(coverFile, []byte(content), 0o600)
		return nil, nil, nil
	}

	err := Run(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockedGoBelowThreshold verifies Run fails when Go coverage is low.
func TestRunMockedGoBelowThreshold(t *testing.T) {
	origRunner := coverCmdRunner
	origLook := coverLookPath
	defer func() {
		coverCmdRunner = origRunner
		coverLookPath = origLook
	}()

	coverLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main_test.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		callNum++
		if callNum == 1 {
			return []byte("example.com/test\n"), nil, nil
		}
		coverFile := filepath.Join(dir, "build", "coverage.out")
		content := `mode: atomic
example.com/test/file.go:1.1,2.2 50 1
example.com/test/file.go:3.1,4.2 50 0
`
		os.WriteFile(coverFile, []byte(content), 0o600)
		return nil, nil, nil
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected error for low coverage")
	}
}

// TestRunMockedGoError verifies Run when Go coverage errors.
func TestRunMockedGoError(t *testing.T) {
	origRunner := coverCmdRunner
	origLook := coverLookPath
	defer func() {
		coverCmdRunner = origRunner
		coverLookPath = origLook
	}()

	coverLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		return nil, nil, fmt.Errorf("go failed")
	}

	dir := t.TempDir()
	err := Run(dir)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunMockedNoTests verifies Run when no tests exist.
func TestRunMockedNoTests(t *testing.T) {
	origRunner := coverCmdRunner
	origLook := coverLookPath
	defer func() {
		coverCmdRunner = origRunner
		coverLookPath = origLook
	}()

	coverLookPath = func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		return []byte(""), nil, nil
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockedCppBelowThreshold verifies Run fails when C++ coverage is low.
func TestRunMockedCppBelowThreshold(t *testing.T) {
	origRunner := coverCmdRunner
	origLook := coverLookPath
	defer func() {
		coverCmdRunner = origRunner
		coverLookPath = origLook
	}()

	coverLookPath = func(name string) (string, error) {
		if name == "gcov" {
			return "/usr/bin/gcov", nil
		}
		return "", fmt.Errorf("not found")
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Set up C++ test sources and coverage build.
	testDir := filepath.Join(dir, "libcoffin", "test")
	if err := os.MkdirAll(testDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "test.cpp"), []byte("// test"), 0o600); err != nil {
		t.Fatal(err)
	}
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test.gcno"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "test.gcda"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	callNum := 0
	coverCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) {
		callNum++
		if callNum == 1 {
			// go list - no packages.
			return []byte(""), nil, nil
		}
		// gcov.
		return []byte("Lines executed:50.00% of 100\n"), nil, nil
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected error for low C++ coverage")
	}
}

// TestDefaultCoverCmdRunnerError verifies the default runner.
func TestDefaultCoverCmdRunnerError(t *testing.T) {
	_, _, err := defaultCoverCmdRunner("", "nonexistent-command-xyz-123")
	if err == nil {
		t.Error("expected error for nonexistent command")
	}
}

// TestDefaultCoverCmdRunnerSuccess verifies the default runner with true.
func TestDefaultCoverCmdRunnerSuccess(t *testing.T) {
	_, _, err := defaultCoverCmdRunner("", "true")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}
