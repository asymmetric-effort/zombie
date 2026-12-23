package cmd

import (
	"fmt"
	"os"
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

// Dispatch parses os.Args and runs the appropriate subcommand.
// It prints an error and exits non-zero on failure.
func Dispatch() {
	args := os.Args[1:]
	if len(args) == 0 {
		runHelp(nil)
		return
	}

	name := args[0]
	c := Get(name)
	if c == nil {
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", name)
		os.Exit(1)
	}

	if err := c.Run(args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}
