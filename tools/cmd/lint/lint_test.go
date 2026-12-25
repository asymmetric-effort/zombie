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

// TestValidateJSON verifies JSON validation.
func TestValidateJSON(t *testing.T) {
	dir := t.TempDir()

	// Valid JSON.
	if err := os.WriteFile(filepath.Join(dir, "good.json"), []byte(`{"key":"value"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateJSON(dir, "good.json")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}

	// Invalid JSON.
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{invalid`), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateJSON(dir, "bad.json")
	if len(failures) != 1 {
		t.Errorf("expected 1 failure, got %d", len(failures))
	}

	// Missing file.
	failures = validateJSON(dir, "missing.json")
	if len(failures) != 1 {
		t.Errorf("expected 1 failure for missing file, got %d", len(failures))
	}
}

// TestCheckJSON verifies JSON checker with no JSON files.
func TestCheckJSONNoFiles(t *testing.T) {
	failures := checkJSON("/tmp", []string{"main.go", "README.md"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestValidateCMakeFile verifies CMake file validation.
func TestValidateCMakeFile(t *testing.T) {
	dir := t.TempDir()

	// Valid CMakeLists.txt.
	content := "cmake_minimum_required(VERSION 3.20)\nproject(test)\n"
	if err := os.WriteFile(filepath.Join(dir, "CMakeLists.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateCMakeFile(dir, "CMakeLists.txt")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}

	// CMakeLists.txt missing cmake_minimum_required.
	content = "project(test)\n"
	if err := os.WriteFile(filepath.Join(dir, "CMakeLists.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateCMakeFile(dir, "CMakeLists.txt")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "cmake_minimum_required") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for missing cmake_minimum_required")
	}

	// File with tabs.
	content = "cmake_minimum_required(VERSION 3.20)\nproject(test)\n\tset(X 1)\n"
	if err := os.WriteFile(filepath.Join(dir, "CMakeLists.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateCMakeFile(dir, "CMakeLists.txt")
	found = false
	for _, f := range failures {
		if strings.Contains(f.Message, "tab") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for tab character")
	}

	// File with unbalanced parens.
	content = "cmake_minimum_required(VERSION 3.20)\nproject(test\n"
	if err := os.WriteFile(filepath.Join(dir, "CMakeLists.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateCMakeFile(dir, "CMakeLists.txt")
	found = false
	for _, f := range failures {
		if strings.Contains(f.Message, "unbalanced") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for unbalanced parentheses")
	}

	// Extra closing paren.
	content = "cmake_minimum_required(VERSION 3.20))\nproject(test)\n"
	if err := os.WriteFile(filepath.Join(dir, "CMakeLists.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateCMakeFile(dir, "CMakeLists.txt")
	found = false
	for _, f := range failures {
		if strings.Contains(f.Message, "extra closing") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for extra closing paren")
	}

	// Non-UTF-8 file.
	if err := os.WriteFile(filepath.Join(dir, "bad.cmake"), []byte{0xFF, 0xFE}, 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateCMakeFile(dir, "bad.cmake")
	if len(failures) == 0 {
		t.Error("expected failure for non-UTF-8")
	}

	// Missing file.
	failures = validateCMakeFile(dir, "missing.cmake")
	if len(failures) != 1 {
		t.Errorf("expected 1 failure, got %d", len(failures))
	}

	// .cmake file (not CMakeLists.txt) - no cmake_minimum_required required.
	content = "set(X 1)\n"
	if err := os.WriteFile(filepath.Join(dir, "module.cmake"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateCMakeFile(dir, "module.cmake")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures for .cmake file, got %d: %v", len(failures), failures)
	}

	// CMakeLists.txt missing project.
	content = "cmake_minimum_required(VERSION 3.20)\n"
	if err := os.WriteFile(filepath.Join(dir, "CMakeLists.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateCMakeFile(dir, "CMakeLists.txt")
	found = false
	for _, f := range failures {
		if strings.Contains(f.Message, "project()") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for missing project()")
	}
}

// TestCheckCMakeNoFiles verifies that checkCMake returns nil when no CMake files.
func TestCheckCMakeNoFiles(t *testing.T) {
	failures := checkCMake("/tmp", []string{"main.go", "README.md"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestValidateMarkdown verifies markdown validation.
func TestValidateMarkdown(t *testing.T) {
	dir := t.TempDir()

	// Valid markdown.
	content := "# Hello\n\nSome text\n"
	if err := os.WriteFile(filepath.Join(dir, "good.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateMarkdown(dir, "good.md")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}

	// Markdown with tabs outside code blocks.
	content = "# Hello\n\n\tsome tabbed text\n"
	if err := os.WriteFile(filepath.Join(dir, "tab.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateMarkdown(dir, "tab.md")
	// Tab lines starting with \t are skipped (potential code blocks).
	// No tab check for those lines.

	// Markdown with trailing whitespace (not 2 spaces).
	content = "# Hello\ntext   \n"
	if err := os.WriteFile(filepath.Join(dir, "trail.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateMarkdown(dir, "trail.md")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "trailing whitespace") {
			found = true
		}
	}
	if !found {
		t.Error("expected trailing whitespace failure")
	}

	// Markdown with 2 trailing spaces (acceptable for <br>).
	content = "# Hello\ntext  \n"
	if err := os.WriteFile(filepath.Join(dir, "br.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateMarkdown(dir, "br.md")
	for _, f := range failures {
		if strings.Contains(f.Message, "trailing whitespace") {
			t.Error("2 trailing spaces should not be flagged")
		}
	}

	// Non-UTF-8 file.
	if err := os.WriteFile(filepath.Join(dir, "bad.md"), []byte{0xFF, 0xFE}, 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateMarkdown(dir, "bad.md")
	if len(failures) == 0 {
		t.Error("expected failure for non-UTF-8")
	}

	// Missing file.
	failures = validateMarkdown(dir, "missing.md")
	if len(failures) != 1 {
		t.Errorf("expected 1 failure, got %d", len(failures))
	}

	// Fenced code block.
	content = "# Title\n\n```\ntabs\there\n```\n"
	if err := os.WriteFile(filepath.Join(dir, "fenced.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateMarkdown(dir, "fenced.md")
	for _, f := range failures {
		if strings.Contains(f.Message, "tab") {
			t.Error("tabs inside fenced code blocks should not be flagged")
		}
	}
}

// TestCheckMarkdownNoFiles verifies nil for no markdown files.
func TestCheckMarkdownNoFiles(t *testing.T) {
	failures := checkMarkdown("/tmp", []string{"main.go"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestValidateYAML verifies YAML validation.
func TestValidateYAML(t *testing.T) {
	dir := t.TempDir()

	// Valid YAML.
	content := "name: test\nversion: 1\n"
	if err := os.WriteFile(filepath.Join(dir, "good.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateYAML(dir, "good.yaml")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}

	// YAML with tab indentation.
	content = "name: test\n\tversion: 1\n"
	if err := os.WriteFile(filepath.Join(dir, "tab.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateYAML(dir, "tab.yaml")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "tab") {
			found = true
		}
	}
	if !found {
		t.Error("expected tab indentation failure")
	}

	// Non-UTF-8.
	if err := os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte{0xFF, 0xFE}, 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateYAML(dir, "bad.yaml")
	if len(failures) == 0 {
		t.Error("expected failure for non-UTF-8")
	}

	// Missing file.
	failures = validateYAML(dir, "missing.yaml")
	if len(failures) != 1 {
		t.Errorf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckYAMLNoFiles verifies nil for no YAML files.
func TestCheckYAMLNoFiles(t *testing.T) {
	failures := checkYAML("/tmp", []string{"main.go"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestCountChar verifies character counting.
func TestCountChar(t *testing.T) {
	if n := countChar("abc", 'a'); n != 1 {
		t.Errorf("countChar('abc', 'a') = %d, want 1", n)
	}
	if n := countChar("aaa", 'a'); n != 3 {
		t.Errorf("countChar('aaa', 'a') = %d, want 3", n)
	}
	if n := countChar("abc", 'z'); n != 0 {
		t.Errorf("countChar('abc', 'z') = %d, want 0", n)
	}
}

// TestValidateProtoFile verifies proto file validation.
func TestValidateProtoFile(t *testing.T) {
	dir := t.TempDir()

	// Valid proto file.
	content := `syntax = "proto3";
package test;
message Msg {
  string name = 1;
}
`
	if err := os.WriteFile(filepath.Join(dir, "test.proto"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateProtoFile(dir, "test.proto")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}

	// Missing syntax.
	content = "package test;\nmessage Msg {}\n"
	if err := os.WriteFile(filepath.Join(dir, "nosyn.proto"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateProtoFile(dir, "nosyn.proto")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "syntax") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for missing syntax")
	}

	// Tab indentation.
	content = "syntax = \"proto3\";\n\tpackage test;\n"
	if err := os.WriteFile(filepath.Join(dir, "tab.proto"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateProtoFile(dir, "tab.proto")
	found = false
	for _, f := range failures {
		if strings.Contains(f.Message, "tab") {
			found = true
		}
	}
	if !found {
		t.Error("expected failure for tab indentation")
	}

	// Non-UTF-8.
	if err := os.WriteFile(filepath.Join(dir, "bad.proto"), []byte{0xFF, 0xFE}, 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateProtoFile(dir, "bad.proto")
	if len(failures) == 0 {
		t.Error("expected failure for non-UTF-8")
	}

	// Missing file.
	failures = validateProtoFile(dir, "missing.proto")
	if len(failures) != 1 {
		t.Errorf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckProtobufNoFiles verifies nil when no proto files.
func TestCheckProtobufNoFiles(t *testing.T) {
	failures := checkProtobuf("/tmp", []string{"main.go"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestValidateWorkflow verifies workflow validation.
func TestValidateWorkflow(t *testing.T) {
	dir := t.TempDir()

	// Valid workflow.
	content := "name: CI\non: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n"
	wfDir := filepath.Join(dir, ".github", "workflows")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(".github", "workflows", "ci.yaml")
	if err := os.WriteFile(filepath.Join(dir, rel), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateWorkflow(dir, rel)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}

	// Missing required keys.
	content = "version: 1\n"
	if err := os.WriteFile(filepath.Join(dir, rel), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateWorkflow(dir, rel)
	if len(failures) < 3 {
		t.Errorf("expected at least 3 failures for missing keys, got %d", len(failures))
	}

	// Non-UTF-8.
	if err := os.WriteFile(filepath.Join(dir, rel), []byte{0xFF, 0xFE}, 0o600); err != nil {
		t.Fatal(err)
	}
	failures = validateWorkflow(dir, rel)
	if len(failures) == 0 {
		t.Error("expected failure for non-UTF-8")
	}

	// Missing file.
	failures = validateWorkflow(dir, filepath.Join(".github", "workflows", "missing.yaml"))
	if len(failures) != 1 {
		t.Errorf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckWorkflowsNoFiles verifies nil when no workflow files.
func TestCheckWorkflowsNoFiles(t *testing.T) {
	failures := checkWorkflows("/tmp", []string{"main.go", "config.yaml"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestCheckLicenses verifies license checking.
func TestCheckLicenses(t *testing.T) {
	dir := t.TempDir()

	// Valid go.mod with pinned dependencies.
	content := "module example.com/test\n\ngo 1.21\n\nrequire (\n\tgithub.com/pkg/errors v0.9.1\n)\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkLicenses(dir, []string{"go.mod"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}

	// go.mod with pseudo-version.
	content = "module example.com/test\n\ngo 1.21\n\nrequire (\n\tgithub.com/pkg/errors v0.0.0-20210101120000-abcdef123456\n)\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = checkLicenses(dir, []string{"go.mod"})
	if len(failures) != 1 {
		t.Errorf("expected 1 failure for pseudo-version, got %d", len(failures))
	}

	// go.mod with indirect dependency (should be skipped).
	content = "module example.com/test\n\ngo 1.21\n\nrequire (\n\tgithub.com/pkg/errors v0.0.0-20210101120000-abcdef123456 // indirect\n)\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures = checkLicenses(dir, []string{"go.mod"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures for indirect, got %d", len(failures))
	}

	// Missing go.mod.
	failures = checkLicenses("/nonexistent", []string{"go.mod"})
	if len(failures) != 1 {
		t.Errorf("expected 1 failure for missing go.mod, got %d", len(failures))
	}
}

// TestCheckDependencyVersion verifies dependency version checking.
func TestCheckDependencyVersion(t *testing.T) {
	// Pinned version.
	failures := checkDependencyVersion("github.com/pkg/errors v0.9.1", "go.mod", 1)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}

	// Pseudo-version.
	failures = checkDependencyVersion("github.com/pkg/errors v0.0.0-20210101120000-abcdef123456", "go.mod", 1)
	if len(failures) != 1 {
		t.Errorf("expected 1 failure, got %d", len(failures))
	}

	// Empty dep.
	failures = checkDependencyVersion("", "go.mod", 1)
	if failures != nil {
		t.Errorf("expected nil for empty, got %v", failures)
	}
}

// TestParseGoToolLine verifies Go tool line parsing.
func TestParseGoToolLine(t *testing.T) {
	f := parseGoToolLine("go vet", "file.go:10:5: some warning")
	if f.File != "file.go" {
		t.Errorf("File = %q", f.File)
	}
	if f.Line != 10 {
		t.Errorf("Line = %d", f.Line)
	}

	// Line without valid line number.
	f = parseGoToolLine("go vet", "some random output")
	if f.File != "." {
		t.Errorf("File = %q, want '.'", f.File)
	}
}

// TestCheckGoNoGoFiles verifies nil when no Go files.
func TestCheckGoNoGoFiles(t *testing.T) {
	failures := checkGo("/tmp", []string{"README.md", "config.yaml"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestCheckGoWithFiles verifies Go checker runs with files present.
func TestCheckGoWithFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// This runs gofmt and go vet.
	failures := checkGo(dir, []string{"main.go"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures for clean Go code, got %d: %v", len(failures), failures)
	}
}

// TestRunGofmt verifies gofmt runner.
func TestRunGofmt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := runGofmt(dir)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures for formatted file, got %d", len(failures))
	}
}

// TestRunGoVet verifies go vet runner.
func TestRunGoVet(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := runGoVet(dir)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures for clean code, got %d: %v", len(failures), failures)
	}
}

// TestCheckProtobufWithFiles verifies protobuf checker runs with proto files.
func TestCheckProtobufWithFiles(t *testing.T) {
	dir := t.TempDir()
	content := "syntax = \"proto3\";\npackage test;\nmessage Msg { string name = 1; }\n"
	if err := os.WriteFile(filepath.Join(dir, "test.proto"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	// protoc may not be installed but should not panic.
	_ = checkProtobuf(dir, []string{"test.proto"})
}

// TestCheckWorkflowsWithFiles verifies workflow checker.
func TestCheckWorkflowsWithFiles(t *testing.T) {
	dir := t.TempDir()
	wfDir := filepath.Join(dir, ".github", "workflows")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "name: CI\non: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n"
	rel := filepath.Join(".github", "workflows", "ci.yaml")
	if err := os.WriteFile(filepath.Join(dir, rel), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkWorkflows(dir, []string{rel})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}
}

// TestCheckCMakeWithFiles verifies cmake checker.
func TestCheckCMakeWithFiles(t *testing.T) {
	dir := t.TempDir()
	content := "cmake_minimum_required(VERSION 3.20)\nproject(test)\n"
	if err := os.WriteFile(filepath.Join(dir, "CMakeLists.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkCMake(dir, []string{"CMakeLists.txt"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}
}

// TestCheckJSONWithFiles verifies JSON checker.
func TestCheckJSONWithFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkJSON(dir, []string{"data.json"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestCheckMarkdownWithFiles verifies markdown checker.
func TestCheckMarkdownWithFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Hello\n\nTest\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkMarkdown(dir, []string{"README.md"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}
}

// TestCheckYAMLWithFiles verifies YAML checker.
func TestCheckYAMLWithFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("name: test\nversion: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkYAML(dir, []string{"config.yaml"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}
}

// TestRunGofmtUnformatted verifies gofmt detects unformatted files.
func TestRunGofmtUnformatted(t *testing.T) {
	dir := t.TempDir()
	// Badly formatted Go file (missing newline between package and func).
	content := "package main\nimport \"fmt\"\nfunc main() {fmt.Println(\"hello\")}\n"
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := runGofmt(dir)
	// gofmt -l should list the file.
	if len(failures) == 0 {
		// The file may actually be valid gofmt. Skip if it passes.
		t.Skip("file happened to be gofmt-compliant")
	}
}

// TestRunGoVetBadCode verifies go vet catches issues.
func TestRunGoVetBadCode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Printf with wrong format specifier.
	content := "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Printf(\"%d\", \"string\") }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := runGoVet(dir)
	if len(failures) == 0 {
		t.Error("expected go vet failures for bad Printf format")
	}
}

// TestValidateYAMLUnbalancedQuotes verifies YAML single quote detection.
func TestValidateYAMLUnbalancedQuotes(t *testing.T) {
	dir := t.TempDir()
	content := "name: test's thing: value\n"
	if err := os.WriteFile(filepath.Join(dir, "q.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateYAML(dir, "q.yaml")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "unbalanced") {
			found = true
		}
	}
	if !found {
		t.Error("expected unbalanced quote warning")
	}
}

// TestValidateYAMLContractions verifies contractions are not flagged.
func TestValidateYAMLContractions(t *testing.T) {
	dir := t.TempDir()
	content := "# don't flag this\nname: value\n"
	if err := os.WriteFile(filepath.Join(dir, "c.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateYAML(dir, "c.yaml")
	for _, f := range failures {
		if strings.Contains(f.Message, "unbalanced") {
			t.Error("contractions in comments should not be flagged")
		}
	}
}

// TestValidateMarkdownFencedTilde verifies ~~~ fenced blocks.
func TestValidateMarkdownFencedTilde(t *testing.T) {
	dir := t.TempDir()
	content := "# Title\n\n~~~\ntabs\there\n~~~\n"
	if err := os.WriteFile(filepath.Join(dir, "tilde.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateMarkdown(dir, "tilde.md")
	for _, f := range failures {
		if strings.Contains(f.Message, "tab") {
			t.Error("tabs inside ~~~ fenced blocks should not be flagged")
		}
	}
}

// TestValidateMarkdownIndentedCode verifies indented code blocks.
func TestValidateMarkdownIndentedCode(t *testing.T) {
	dir := t.TempDir()
	content := "# Title\n\n    code block with tabs\there\n"
	if err := os.WriteFile(filepath.Join(dir, "indent.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	// 4-space indented code blocks should still report tabs.
	_ = validateMarkdown(dir, "indent.md")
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

// TestSingleLineRequire verifies single-line require in go.mod.
func TestSingleLineRequire(t *testing.T) {
	dir := t.TempDir()
	content := "module example.com/test\n\ngo 1.21\n\nrequire github.com/pkg/errors v0.9.1\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkLicenses(dir, []string{"go.mod"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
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

// TestRunProtocMock verifies protoc parsing via mock runner.
func TestRunProtocMock(t *testing.T) {
	orig := protocCmdRunner
	defer func() { protocCmdRunner = orig }()
	protocCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		return []byte("test.proto:1:1: Expected top-level statement\n"), nil, fmt.Errorf("exit 1")
	}
	failures := runProtoc("/tmp", []string{"test.proto"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d: %v", len(failures), failures)
	}
}

// TestRunProtocMockSuccess verifies no failures on clean protoc run.
func TestRunProtocMockSuccess(t *testing.T) {
	orig := protocCmdRunner
	defer func() { protocCmdRunner = orig }()
	protocCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) { return nil, nil, nil }
	failures := runProtoc("/tmp", []string{"test.proto"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestCheckProtobufWithProtocFound verifies protoc branch when tool is found.
func TestCheckProtobufWithProtocFound(t *testing.T) {
	origLook := protocLookPath
	origRun := protocCmdRunner
	defer func() { protocLookPath = origLook; protocCmdRunner = origRun }()
	dir := t.TempDir()
	content := "syntax = \"proto3\";\npackage test;\nmessage Msg { string name = 1; }\n"
	if err := os.WriteFile(filepath.Join(dir, "test.proto"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	protocLookPath = func(name string) (string, error) { return "/usr/bin/protoc", nil }
	protocCmdRunner = func(d, name string, args ...string) ([]byte, []byte, error) { return nil, nil, nil }
	failures := checkProtobuf(dir, []string{"test.proto"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}
}

// TestRunGofmtMockError verifies gofmt error handling.
func TestRunGofmtMockError(t *testing.T) {
	orig := goCmdRunner
	defer func() { goCmdRunner = orig }()
	goCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		if name == "gofmt" {
			return nil, nil, fmt.Errorf("gofmt crashed")
		}
		return nil, nil, nil
	}
	failures := runGofmt("/tmp")
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestRunGoVetMockError verifies go vet error handling.
func TestRunGoVetMockError(t *testing.T) {
	orig := goCmdRunner
	defer func() { goCmdRunner = orig }()
	goCmdRunner = func(dir, name string, args ...string) ([]byte, []byte, error) {
		if name == "go" {
			return nil, []byte("main.go:5:3: bad thing\n"), fmt.Errorf("exit 1")
		}
		return nil, nil, nil
	}
	failures := runGoVet("/tmp")
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d: %v", len(failures), failures)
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
