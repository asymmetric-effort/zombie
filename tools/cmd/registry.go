package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

var commands = make(map[string]*Command)

// Register adds a command to the global registry.
func Register(c *Command) {
	commands[c.Name] = c
}

// Get returns the command registered under name, or nil.
func Get(name string) *Command {
	return commands[name]
}

// All returns all registered commands sorted by name.
func All() []*Command {
	out := make([]*Command, 0, len(commands))
	for _, c := range commands {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// exitFunc is the function used to exit the process.
// Tests replace this to avoid actual os.Exit calls.
var exitFunc = os.Exit

// Dispatch parses os.Args and runs the appropriate subcommand.
// It prints an error and exits non-zero on failure.
func Dispatch() {
	args := os.Args[1:]
	if err := dispatch(args); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		exitFunc(1)
	}
}

// dispatch is the testable core of Dispatch.
func dispatch(args []string) error {
	if len(args) == 0 {
		runHelp(nil)
		return nil
	}

	name := args[0]
	c := Get(name)
	if c == nil {
		return fmt.Errorf("unknown command: %s", name)
	}

	if err := c.Run(args[1:]); err != nil {
		return fmt.Errorf("%s: %v", name, err)
	}
	return nil
}

// FindRepoRoot walks up from the current working directory to find the
// repository root (the directory containing go.mod).
func FindRepoRoot() (string, error) {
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
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

// findRootFunc is the function used by run* functions to find the repo root.
// Tests replace this with a mock.
var findRootFunc = FindRepoRoot
