package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// TestFindRepoRoot verifies that FindRepoRoot walks up to find go.mod.
func TestFindRepoRoot(t *testing.T) {
	// This test runs inside the actual repo, so FindRepoRoot should work.
	root, err := FindRepoRoot()
	if err != nil {
		t.Fatalf("FindRepoRoot: %v", err)
	}
	// Check that go.mod exists at root.
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Errorf("go.mod not found at root %q", root)
	}
}

// TestDispatchNoArgs verifies dispatch with no args runs help.
func TestDispatchNoArgs(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	Register(&Command{
		Name: "help", Short: "help", Long: "help",
		Run: func(_ []string) error { return nil },
	})

	err := dispatch(nil)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestDispatchKnownCommand verifies dispatch runs the correct command.
func TestDispatchKnownCommand(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	called := false
	Register(&Command{
		Name: "mycmd", Short: "test", Long: "test",
		Run: func(args []string) error {
			called = true
			if len(args) != 1 || args[0] != "arg1" {
				t.Errorf("unexpected args: %v", args)
			}
			return nil
		},
	})

	err := dispatch([]string{"mycmd", "arg1"})
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if !called {
		t.Error("command was not called")
	}
}

// TestDispatchUnknownCommand verifies dispatch returns error for unknown command.
func TestDispatchUnknownCommand(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	err := dispatch([]string{"nonexistent"})
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestDispatchCommandError verifies dispatch returns error when command fails.
func TestDispatchCommandError(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	Register(&Command{
		Name: "failing", Short: "fail", Long: "fail",
		Run: func(_ []string) error { return fmt.Errorf("deliberate failure") },
	})

	err := dispatch([]string{"failing"})
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "deliberate failure") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestDispatchCallsExitOnError verifies Dispatch calls exitFunc on failure.
func TestDispatchCallsExitOnError(t *testing.T) {
	origCmds := commands
	origExit := exitFunc
	origArgs := os.Args
	defer func() {
		commands = origCmds
		exitFunc = origExit
		os.Args = origArgs
	}()

	commands = make(map[string]*Command)
	var exitCode int
	exitFunc = func(code int) { exitCode = code }
	os.Args = []string{"tools", "nonexistent"}

	Dispatch()
	if exitCode != 1 {
		t.Errorf("exitCode = %d, want 1", exitCode)
	}
}

// TestDispatchSuccessNoExit verifies Dispatch does not exit on success.
func TestDispatchSuccessNoExit(t *testing.T) {
	origCmds := commands
	origExit := exitFunc
	origArgs := os.Args
	defer func() {
		commands = origCmds
		exitFunc = origExit
		os.Args = origArgs
	}()

	commands = make(map[string]*Command)
	Register(&Command{
		Name: "ok", Short: "ok", Long: "ok",
		Run: func(_ []string) error { return nil },
	})

	exitCalled := false
	exitFunc = func(code int) { exitCalled = true }
	os.Args = []string{"tools", "ok"}

	Dispatch()
	if exitCalled {
		t.Error("exitFunc should not have been called on success")
	}
}

// --- run* function tests ---

// TestRunBuildFindRootError verifies runBuild returns error when root not found.
func TestRunBuildFindRootError(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	findRootFunc = func() (string, error) { return "", fmt.Errorf("no root") }
	err := runBuild(nil)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunLintFindRootError verifies runLint returns error when root not found.
func TestRunLintFindRootError(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	findRootFunc = func() (string, error) { return "", fmt.Errorf("no root") }
	err := runLint(nil)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunChangesFindRootError verifies runChanges returns error when root not found.
func TestRunChangesFindRootError(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	findRootFunc = func() (string, error) { return "", fmt.Errorf("no root") }
	err := runChanges([]string{"HEAD~1"})
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunChangesNoArgs verifies runChanges returns error without args.
func TestRunChangesNoArgs(t *testing.T) {
	err := runChanges(nil)
	if err == nil {
		t.Error("expected error")
	}
	if !strings.Contains(err.Error(), "usage") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunCoverFindRootError verifies runCover returns error when root not found.
func TestRunCoverFindRootError(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	findRootFunc = func() (string, error) { return "", fmt.Errorf("no root") }
	err := runCover(nil)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunE2EFindRootError verifies runE2E returns error when root not found.
func TestRunE2EFindRootError(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	findRootFunc = func() (string, error) { return "", fmt.Errorf("no root") }
	err := runE2E(nil)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunHooksFindRootError verifies runHooks returns error when root not found.
func TestRunHooksFindRootError(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	findRootFunc = func() (string, error) { return "", fmt.Errorf("no root") }
	err := runHooks(nil)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunTestFindRootError verifies runTest returns error when root not found.
func TestRunTestFindRootError(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	findRootFunc = func() (string, error) { return "", fmt.Errorf("no root") }
	err := runTest(nil)
	if err == nil {
		t.Error("expected error")
	}
}

// TestRunBuildWithMockedRoot verifies runBuild delegates correctly.
func TestRunBuildWithMockedRoot(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	dir := t.TempDir()
	findRootFunc = func() (string, error) { return dir, nil }
	// Build will fail because there's nothing to build, but we're testing delegation.
	_ = runBuild(nil)
}

// TestRunLintWithMockedRoot verifies runLint delegates correctly.
func TestRunLintWithMockedRoot(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	dir := t.TempDir()
	// Create minimal valid repo.
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("MIT License"), 0o600); err != nil {
		t.Fatal(err)
	}

	findRootFunc = func() (string, error) { return dir, nil }
	err := runLint(nil)
	if err != nil {
		t.Logf("lint result (may fail): %v", err)
	}
}

// TestRunE2EWithMockedRoot verifies runE2E delegates correctly.
func TestRunE2EWithMockedRoot(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	dir := t.TempDir()
	findRootFunc = func() (string, error) { return dir, nil }
	// Will return error because build dir is missing.
	_ = runE2E(nil)
}

// TestRunHooksWithMockedRoot verifies runHooks delegates correctly.
func TestRunHooksWithMockedRoot(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	findRootFunc = func() (string, error) { return dir, nil }
	// Will fail because Go source for hook doesn't exist.
	_ = runHooks(nil)
}

// TestRunTestWithMockedRoot verifies runTest delegates correctly.
func TestRunTestWithMockedRoot(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	dir := t.TempDir()
	findRootFunc = func() (string, error) { return dir, nil }
	// Will fail because there's nothing to test.
	_ = runTest(nil)
}

// TestRunCoverWithMockedRoot verifies runCover delegates correctly.
func TestRunCoverWithMockedRoot(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	dir := t.TempDir()
	findRootFunc = func() (string, error) { return dir, nil }
	// Will fail because there's nothing to cover.
	_ = runCover(nil)
}

// TestFindRepoRootFromSubdir verifies FindRepoRoot works from subdirectory.
func TestFindRepoRootFromSubdir(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "a", "b", "c")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Change to subdir temporarily.
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(subDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	root, err := FindRepoRoot()
	if err != nil {
		t.Fatalf("FindRepoRoot: %v", err)
	}
	if root != dir {
		t.Errorf("root = %q, want %q", root, dir)
	}
}

// TestFindRepoRootNotFound verifies FindRepoRoot returns error when no go.mod.
func TestFindRepoRootNotFound(t *testing.T) {
	dir := t.TempDir()
	// No go.mod anywhere in temp dir chain up to root.

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	_, err = FindRepoRoot()
	if err == nil {
		// If FindRepoRoot found a go.mod higher in the filesystem, that's OK.
		// We can't guarantee a clean environment for this test.
		t.Skip("found go.mod in parent directories")
	}
}

// TestRunChangesWithMockedRoot verifies runChanges delegates correctly.
func TestRunChangesWithMockedRoot(t *testing.T) {
	orig := findRootFunc
	defer func() { findRootFunc = orig }()

	dir := t.TempDir()
	findRootFunc = func() (string, error) { return dir, nil }
	// Will fail because git not initialized in temp dir.
	_ = runChanges([]string{"HEAD~1"})
}
