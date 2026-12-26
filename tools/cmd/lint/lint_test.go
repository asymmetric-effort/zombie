package lint

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDiscoverFilesSkipsGit verifies that discoverFiles skips .git directory.
func TestDiscoverFilesSkipsGit(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
	}

	files, err := discoverFiles(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		if strings.HasPrefix(f, ".git") {
			t.Errorf("found .git file: %s", f)
		}
	}

	found := false
	for _, f := range files {
		if f == "main.go" {
			found = true
		}
	}
	if !found {
		t.Error("expected main.go in discovered files")
	}
}

// TestDiscoverFilesSkipsClaude verifies that .claude directory is skipped.
func TestDiscoverFilesSkipsClaude(t *testing.T) {
	dir := t.TempDir()
	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claudeDir, "session"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}

	files, err := discoverFiles(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		if strings.HasPrefix(f, ".claude") {
			t.Errorf("found .claude file: %s", f)
		}
	}
}

// TestDiscoverFilesSkipsBuild verifies that build directory is skipped.
func TestDiscoverFilesSkipsBuild(t *testing.T) {
	dir := t.TempDir()
	buildDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buildDir, "output"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}

	files, err := discoverFiles(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		if strings.HasPrefix(f, "build") {
			t.Errorf("found build file: %s", f)
		}
	}
}

// TestDiscoverFilesSkipsGitkeep verifies that .gitkeep files are skipped.
func TestDiscoverFilesSkipsGitkeep(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, ".gitkeep"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	files, err := discoverFiles(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		if filepath.Base(f) == ".gitkeep" {
			t.Errorf("found .gitkeep: %s", f)
		}
	}
}

// TestDiscoverFilesSubdirectories verifies that files in subdirectories are discovered.
func TestDiscoverFilesSubdirectories(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "pkg", "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "lib.go"), []byte("package sub"), 0o600); err != nil {
		t.Fatal(err)
	}

	files, err := discoverFiles(dir)
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, f := range files {
		if f == filepath.Join("pkg", "sub", "lib.go") {
			found = true
		}
	}
	if !found {
		t.Error("expected pkg/sub/lib.go in discovered files")
	}
}

// TestRunCleanRepo verifies that a clean repo passes lint.
func TestRunCleanRepo(t *testing.T) {
	dir := t.TempDir()

	// Create a minimal valid repo structure with go.mod.
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("MIT License"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err != nil {
		t.Errorf("expected clean lint, got: %v", err)
	}
}

// TestRunWithUnknownFile verifies that unknown file types are caught.
func TestRunWithUnknownFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.xyz"), []byte("unknown"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected lint failure for unknown file type")
	}
}

// TestRunNoFiles verifies no failures for empty directory (with go.mod).
func TestRunNoFiles(t *testing.T) {
	dir := t.TempDir()
	// Even empty repos need go.mod for the license checker.
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Run(dir)
	if err != nil {
		t.Errorf("expected clean lint for empty dir, got: %v", err)
	}
}

// TestIsBinaryFile verifies binary detection.
func TestIsBinaryFile(t *testing.T) {
	dir := t.TempDir()

	// Text file.
	if err := os.WriteFile(filepath.Join(dir, "text.txt"), []byte("hello world"), 0o600); err != nil {
		t.Fatal(err)
	}
	if isBinaryFile(dir, "text.txt") {
		t.Error("text file should not be detected as binary")
	}

	// Binary file with NUL bytes.
	if err := os.WriteFile(filepath.Join(dir, "bin"), []byte{0x00, 0x01, 0x02}, 0o600); err != nil {
		t.Fatal(err)
	}
	if !isBinaryFile(dir, "bin") {
		t.Error("binary file should be detected as binary")
	}
}

// TestIsBinaryFileMissing verifies that missing files return false.
func TestIsBinaryFileMissing(t *testing.T) {
	dir := t.TempDir()
	if isBinaryFile(dir, "nonexistent") {
		t.Error("missing file should not be detected as binary")
	}
}

// TestHasExtension verifies file extension matching.
func TestHasExtension(t *testing.T) {
	if !hasExtension("file.go", ".go") {
		t.Error("expected .go match")
	}
	if !hasExtension("file.GO", ".go") {
		t.Error("expected case-insensitive match")
	}
	if hasExtension("file.py", ".go") {
		t.Error("expected no match for .py against .go")
	}
	if !hasExtension("file.txt", ".txt", ".md") {
		t.Error("expected match with multiple extensions")
	}
	if hasExtension("file.rs", ".go", ".py") {
		t.Error("expected no match")
	}
}

// TestFailureString verifies Failure formatting.
func TestFailureString(t *testing.T) {
	f1 := Failure{File: "foo.go", Line: 10, Message: "bad thing"}
	if f1.String() != "foo.go:10: bad thing" {
		t.Errorf("got %q", f1.String())
	}

	f2 := Failure{File: "bar.go", Message: "another issue"}
	if f2.String() != "bar.go: another issue" {
		t.Errorf("got %q", f2.String())
	}
}

// TestRegisterChecker verifies that registerChecker adds to checkers list.
func TestRegisterChecker(t *testing.T) {
	origCheckers := checkers
	defer func() { checkers = origCheckers }()

	checkers = nil
	called := false
	registerChecker("test", func(root string, files []string) []Failure {
		called = true
		return nil
	})

	if len(checkers) != 1 {
		t.Fatalf("expected 1 checker, got %d", len(checkers))
	}
	if checkers[0].name != "test" {
		t.Errorf("name = %q, want %q", checkers[0].name, "test")
	}

	checkers[0].checker("", nil)
	if !called {
		t.Error("checker was not called")
	}
}

// TestRunCollectsMultipleFailures verifies that Run collects failures from
// multiple checkers.
func TestRunCollectsMultipleFailures(t *testing.T) {
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Create a file with trailing whitespace AND unknown extension.
	if err := os.WriteFile(filepath.Join(dir, "data.xyz"), []byte("text with trailing space \n"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected lint failures")
	}
}

// --- Validation function tests ---

// TestValidatePlaintext verifies encoding and trailing whitespace checks.
func TestValidatePlaintext(t *testing.T) {
	dir := t.TempDir()

	// Valid file.
	if err := os.WriteFile(filepath.Join(dir, "good.txt"), []byte("hello\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validatePlaintext(dir, "good.txt")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}

	// File with trailing whitespace.
	if err := os.WriteFile(filepath.Join(dir, "trail.txt"), []byte("hello   \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validatePlaintext(dir, "trail.txt")
	if len(failures) != 1 {
		t.Errorf("expected 1 failure for trailing whitespace, got %d", len(failures))
	}

	// File with CRLF.
	if err := os.WriteFile(filepath.Join(dir, "crlf.txt"), []byte("hello\r\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validatePlaintext(dir, "crlf.txt")
	if len(failures) == 0 {
		t.Error("expected failure for CRLF")
	}

	// File with CR only.
	if err := os.WriteFile(filepath.Join(dir, "cr.txt"), []byte("hello\rworld"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validatePlaintext(dir, "cr.txt")
	if len(failures) == 0 {
		t.Error("expected failure for CR")
	}

	// Non-UTF-8 file.
	if err := os.WriteFile(filepath.Join(dir, "bad.txt"), []byte{0xFF, 0xFE, 0x00, 0x01}, 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validatePlaintext(dir, "bad.txt")
	if len(failures) == 0 {
		t.Error("expected failure for non-UTF-8")
	}

	// Missing file.
	failures = validatePlaintext(dir, "missing.txt")
	if len(failures) != 1 {
		t.Errorf("expected 1 failure for missing file, got %d", len(failures))
	}
}

// TestCheckCppNoFiles verifies nil when no C++ files.
func TestCheckCppNoFiles(t *testing.T) {
	failures := checkCpp("/tmp", []string{"main.go"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestCheckCppWithFiles verifies C++ checker runs with files present.
func TestCheckCppWithFiles(t *testing.T) {
	dir := t.TempDir()
	content := "int main() { return 0; }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// This may or may not find clang-tidy/cppcheck, but should not panic.
	_ = checkCpp(dir, []string{"main.cpp"})
}

// TestCheckPlaintextBinarySkip verifies binary files are skipped.
func TestCheckPlaintextBinarySkip(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "binary"), []byte{0x00, 0x01, 0x02}, 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkPlaintext(dir, []string{"binary"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures for binary, got %d", len(failures))
	}
}

// TestRunClangTidyMock verifies clang-tidy parsing via mock runner.
func TestRunClangTidyMock(t *testing.T) {
	orig := cppCmdRunner
	defer func() { cppCmdRunner = orig }()
	cppCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		return []byte("main.cpp:10:5: error: some issue\n"), nil, fmt.Errorf("exit 1")
	}
	failures := runClangTidy("/tmp", []string{"main.cpp"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d: %v", len(failures), failures)
	}
}

// TestRunClangTidyMockSuccess verifies no failures on success.
func TestRunClangTidyMockSuccess(t *testing.T) {
	orig := cppCmdRunner
	defer func() { cppCmdRunner = orig }()
	cppCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) { return nil, nil, nil }
	failures := runClangTidy("/tmp", []string{"main.cpp"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestRunClangTidySkipsHeaders verifies header files are skipped.
func TestRunClangTidySkipsHeaders(t *testing.T) {
	orig := cppCmdRunner
	defer func() { cppCmdRunner = orig }()
	called := false
	cppCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) { called = true; return nil, nil, nil }
	_ = runClangTidy("/tmp", []string{"header.h", "another.hpp"})
	if called {
		t.Error("runner should not be called for header files")
	}
}

// TestRunClangTidyFiltersPrefixLines verifies that prefix lines are filtered.
func TestRunClangTidyFiltersPrefixLines(t *testing.T) {
	orig := cppCmdRunner
	defer func() { cppCmdRunner = orig }()
	cppCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		return []byte("clang-tidy version info\nreal error here\n"), nil, fmt.Errorf("exit 1")
	}
	failures := runClangTidy("/tmp", []string{"main.cpp"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d: %v", len(failures), failures)
	}
}

// TestRunCppcheckMock verifies cppcheck parsing via mock runner.
func TestRunCppcheckMock(t *testing.T) {
	orig := cppCmdRunner
	defer func() { cppCmdRunner = orig }()
	cppCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		return nil, []byte("[main.cpp:5]: (error) Memory leak\n"), nil
	}
	failures := runCppcheck("/tmp", []string{"main.cpp"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d: %v", len(failures), failures)
	}
}

// TestRunCppcheckMockClean verifies no failures when cppcheck has no output.
func TestRunCppcheckMockClean(t *testing.T) {
	orig := cppCmdRunner
	defer func() { cppCmdRunner = orig }()
	cppCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) { return nil, nil, nil }
	failures := runCppcheck("/tmp", []string{"main.cpp"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestCheckCppToolsFound verifies checkCpp dispatches when tools are found.
func TestCheckCppToolsFound(t *testing.T) {
	origLook := cppLookPath
	origRun := cppCmdRunner
	defer func() { cppLookPath = origLook; cppCmdRunner = origRun }()
	cppLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	cppCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) { return nil, nil, nil }
	failures := checkCpp("/tmp", []string{"main.cpp"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestCheckCppMixedToolAvailability verifies mixed tool availability.
func TestCheckCppMixedToolAvailability(t *testing.T) {
	origLook := cppLookPath
	origRun := cppCmdRunner
	defer func() { cppLookPath = origLook; cppCmdRunner = origRun }()
	cppLookPath = func(name string) (string, error) {
		if name == "clang-tidy" {
			return "/usr/bin/clang-tidy", nil
		}
		return "", fmt.Errorf("not found")
	}
	cppCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) { return nil, nil, nil }
	failures := checkCpp("/tmp", []string{"main.cpp"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestDiscoverFilesWalkError verifies error propagation from filepath.Walk.
func TestDiscoverFilesWalkError(t *testing.T) {
	_, err := discoverFiles("/nonexistent/path/that/does/not/exist")
	if err == nil {
		t.Error("expected error for nonexistent root")
	}
}

// TestRunDiscoverFilesError verifies Run returns error when discoverFiles fails.
func TestRunDiscoverFilesError(t *testing.T) {
	err := Run("/nonexistent/path/that/does/not/exist")
	if err == nil {
		t.Error("expected error for nonexistent root")
	}
}

// TestCheckRestrictionsAllShebangs verifies detection of all shebang variants.
func TestCheckRestrictionsAllShebangs(t *testing.T) {
	dir := t.TempDir()
	shebangs := []string{
		"#!/bin/bash\n", "#!/bin/sh\n", "#!/usr/bin/env bash\n", "#!/usr/bin/env sh\n",
		"#!/bin/zsh\n", "#!/usr/bin/env zsh\n", "#!/usr/bin/env python3\n",
		"#!/usr/bin/python3\n", "#!/usr/bin/env perl\n", "#!/usr/bin/perl\n",
	}
	for i, s := range shebangs {
		name := fmt.Sprintf("tool%d", i)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s+"content"), 0o600); err != nil {
			t.Fatal(err)
		}
		failures := checkRestrictions(dir, []string{name})
		if len(failures) != 1 {
			t.Errorf("shebang %q: expected 1 failure, got %d", s, len(failures))
		}
	}
}

// TestCheckRestrictionsGNUmakefile verifies GNUmakefile detection.
func TestCheckRestrictionsGNUmakefile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "GNUmakefile"), []byte("all:"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkRestrictions(dir, []string{"GNUmakefile"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckRestrictionsMakefileLower verifies lowercase makefile detection.
func TestCheckRestrictionsMakefileLower(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "makefile"), []byte("all:"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkRestrictions(dir, []string{"makefile"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckRestrictionsShortFile verifies files too short for shebang detection.
func TestCheckRestrictionsShortFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkRestrictions(dir, []string{"x"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestServicesImportSDKLog verifies that every cmd/zombie-* service imports
// the sdk/log package, fulfilling the ROADMAP requirement that services reuse
// the Zombie SDK.
func TestServicesImportSDKLog(t *testing.T) {
	// Find the repo root by walking up from the test directory.
	root, err := findRepoRoot()
	if err != nil {
		t.Skipf("could not find repo root: %v", err)
	}

	services := []string{
		"zombie-cfg",
		"zombie-hub",
		"zombie-edge",
		"zombie-cron",
		"zombie-logs",
		"zombie-stats",
	}

	for _, svc := range services {
		mainPath := filepath.Join(root, "cmd", svc, "main.go")
		content, err := os.ReadFile(mainPath)
		if err != nil {
			t.Errorf("%s: failed to read main.go: %v", svc, err)
			continue
		}
		if !strings.Contains(string(content), "sdk/log") {
			t.Errorf("%s: main.go does not import sdk/log", svc)
		}
	}
}

// findRepoRoot walks up from cwd to find the go.mod file.
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}
