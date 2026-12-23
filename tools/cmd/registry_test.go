package cmd

import (
	"testing"
)

// TestRegisterAndGet verifies that Register adds a command and Get retrieves it.
func TestRegisterAndGet(t *testing.T) {
	// Save and restore the global commands map.
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	c := &Command{
		Name:  "testcmd",
		Short: "A test command",
		Long:  "Detailed help for testcmd.",
		Run:   func(_ []string) error { return nil },
	}
	Register(c)

	got := Get("testcmd")
	if got == nil {
		t.Fatal("expected command, got nil")
	}
	if got.Name != "testcmd" {
		t.Errorf("Name = %q, want %q", got.Name, "testcmd")
	}
	if got.Short != "A test command" {
		t.Errorf("Short = %q", got.Short)
	}
}

// TestGetMissing verifies that Get returns nil for unregistered commands.
func TestGetMissing(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	if Get("nonexistent") != nil {
		t.Error("expected nil for missing command")
	}
}

// TestAll verifies that All returns commands sorted by name.
func TestAll(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	Register(&Command{Name: "charlie", Short: "c", Run: func(_ []string) error { return nil }})
	Register(&Command{Name: "alpha", Short: "a", Run: func(_ []string) error { return nil }})
	Register(&Command{Name: "bravo", Short: "b", Run: func(_ []string) error { return nil }})

	all := All()
	if len(all) != 3 {
		t.Fatalf("All returned %d, want 3", len(all))
	}
	expected := []string{"alpha", "bravo", "charlie"}
	for i, c := range all {
		if c.Name != expected[i] {
			t.Errorf("all[%d].Name = %q, want %q", i, c.Name, expected[i])
		}
	}
}

// TestAllEmpty verifies that All returns empty slice when no commands registered.
func TestAllEmpty(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	all := All()
	if len(all) != 0 {
		t.Errorf("All returned %d, want 0", len(all))
	}
}

// TestRegisterOverwrite verifies that re-registering a command replaces it.
func TestRegisterOverwrite(t *testing.T) {
	orig := commands
	commands = make(map[string]*Command)
	defer func() { commands = orig }()

	Register(&Command{Name: "dup", Short: "first", Run: func(_ []string) error { return nil }})
	Register(&Command{Name: "dup", Short: "second", Run: func(_ []string) error { return nil }})

	c := Get("dup")
	if c == nil {
		t.Fatal("expected command")
	}
	if c.Short != "second" {
		t.Errorf("Short = %q, want %q", c.Short, "second")
	}
}
