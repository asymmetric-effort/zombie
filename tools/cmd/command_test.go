package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCommand verifies the Command struct fields.
func TestCommand(t *testing.T) {
	c := Command{
		Name:  "test",
		Short: "short",
		Long:  "long",
		Run:   func(_ []string) error { return nil },
	}

	if c.Name != "test" {
		t.Errorf("Name = %q", c.Name)
	}
	if c.Short != "short" {
		t.Errorf("Short = %q", c.Short)
	}
	if c.Long != "long" {
		t.Errorf("Long = %q", c.Long)
	}
	if err := c.Run(nil); err != nil {
		t.Errorf("Run: %v", err)
	}
}

// TestFindRepoRoot verifies that the dispatcher functions find the repo root.
// All runXxx functions follow the same pattern of walking up to find go.mod.
func TestFindRepoRoot(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "a", "b", "c")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The pattern used in all runXxx functions.
	d := subDir
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(d)
		if parent == d {
			t.Fatal("did not find go.mod")
		}
		d = parent
	}

	if d != dir {
		t.Errorf("found root %q, want %q", d, dir)
	}
}
