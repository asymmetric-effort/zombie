package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// TestRunHelpNoArgs verifies that help with no arguments lists all commands.
func TestRunHelpNoArgs(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	Register(&Command{Name: "alpha", Short: "do alpha", Run: func(_ []string) error { return nil }})
	Register(&Command{Name: "bravo", Short: "do bravo", Run: func(_ []string) error { return nil }})

	// Capture stdout.
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err := runHelp(nil)

	_ = w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatalf("runHelp returned error: %v", err)
	}

	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	output := buf.String()

	if !strings.Contains(output, "alpha") {
		t.Error("expected output to contain 'alpha'")
	}
	if !strings.Contains(output, "bravo") {
		t.Error("expected output to contain 'bravo'")
	}
	if !strings.Contains(output, "Commands:") {
		t.Error("expected output to contain 'Commands:'")
	}
}

// TestRunHelpWithCommand verifies per-command help output.
func TestRunHelpWithCommand(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	Register(&Command{
		Name:  "mytest",
		Short: "short desc",
		Long:  "Long description of mytest command.",
		Run:   func(_ []string) error { return nil },
	})

	// Capture stdout.
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err := runHelp([]string{"mytest"})

	_ = w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatalf("runHelp returned error: %v", err)
	}

	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	output := buf.String()

	if !strings.Contains(output, "Long description of mytest command.") {
		t.Errorf("expected long description, got: %q", output)
	}
}

// TestRunHelpUnknownCommand verifies error for unknown command.
func TestRunHelpUnknownCommand(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	err := runHelp([]string{"nonexistent"})
	if err == nil {
		t.Fatal("expected error for unknown command")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("error = %v, want 'unknown command'", err)
	}
}
