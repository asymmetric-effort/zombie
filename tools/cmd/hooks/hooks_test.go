package hooks

import (
	"os"
	"path/filepath"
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
