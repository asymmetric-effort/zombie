// Package cmd provides the subcommand dispatch framework for project tools.
package cmd

import "fmt"

// Command describes a single subcommand.
type Command struct {
	// Name is the subcommand name used on the command line.
	Name string

	// Short is a one-line description shown in command listings.
	Short string

	// Long is a detailed description shown by "help <command>".
	Long string

	// Run executes the subcommand with the given arguments.
	// It returns a non-nil error on failure.
	Run func(args []string) error
}

// ErrNotImplemented is returned by subcommands that are not yet implemented.
var ErrNotImplemented = fmt.Errorf("not yet implemented")
