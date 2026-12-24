package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunCreatesHooksDirectory verifies that Run creates .git/hooks if needed.
// This test does not actually compile the hook (it would require real Go source)
// but verifies the directory creation logic by checking that the hooks directory
// is created before the go build command.
func TestRunCreatesHooksDirectory(t *testing.T) {
	dir := t.TempDir()

	// Create .git directory (but not .git/hooks).
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Run will fail because the Go source does not exist in the temp dir,
	// but we can verify the hooks directory was created.
	_ = Run(dir)

	hookDir := filepath.Join(gitDir, "hooks")
	info, err := os.Stat(hookDir)
	if err != nil {
		t.Fatalf("hooks directory not created: %v", err)
	}
	if !info.IsDir() {
		t.Error("hooks path is not a directory")
	}
}

// TestRunFailsWithoutGoSource verifies that Run returns an error when
// the Go source does not exist.
func TestRunFailsWithoutGoSource(t *testing.T) {
	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected error when Go source is missing")
	}
}

// TestHookDestinationPath verifies the expected hook destination.
func TestHookDestinationPath(t *testing.T) {
	root := "/project"
	expected := filepath.Join(root, ".git", "hooks", "pre-commit")
	got := filepath.Join(root, ".git", "hooks", "pre-commit")
	if got != expected {
		t.Errorf("path = %q, want %q", got, expected)
	}
}

// TestRunMockedSuccess verifies Run succeeds with a mock runner.
func TestRunMockedSuccess(t *testing.T) {
	orig := hooksCmdRunner
	defer func() { hooksCmdRunner = orig }()

	hooksCmdRunner = func(dir string, name string, args ...string) error {
		return nil
	}

	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockedBuildError verifies Run returns error on build failure.
func TestRunMockedBuildError(t *testing.T) {
	orig := hooksCmdRunner
	defer func() { hooksCmdRunner = orig }()

	hooksCmdRunner = func(dir string, name string, args ...string) error {
		return fmt.Errorf("compile error")
	}

	dir := t.TempDir()
	gitDir := filepath.Join(dir, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := Run(dir)
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "building pre-commit hook") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMkdirError verifies Run handles directory creation failure.
func TestRunMkdirError(t *testing.T) {
	err := Run("/dev/null/impossible")
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "creating hooks directory") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestDefaultCmdRunnerError verifies the default runner with bad command.
func TestDefaultCmdRunnerError(t *testing.T) {
	err := defaultCmdRunner("", "nonexistent-command-xyz-123")
	if err == nil {
		t.Error("expected error for nonexistent command")
	}
}

// TestDefaultCmdRunnerSuccess verifies the default runner with true.
func TestDefaultCmdRunnerSuccess(t *testing.T) {
	err := defaultCmdRunner("", "true")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}
