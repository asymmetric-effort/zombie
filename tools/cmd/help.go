package cmd

import (
	"fmt"
	"os"
)

func init() {
	Register(&Command{
		Name:  "help",
		Short: "Show help for commands",
		Long:  "Usage: go run ./tools help [<command>]\n\nWith no arguments, lists all available commands.\nWith a command name, shows detailed help for that command.",
		Run:   runHelp,
	})
}

func runHelp(args []string) error {
	if len(args) == 0 {
		fmt.Fprintf(os.Stdout, "Usage: go run ./tools <command>\n\nCommands:\n")
		for _, c := range All() {
			fmt.Fprintf(os.Stdout, "  %-10s %s\n", c.Name, c.Short)
		}
		return nil
	}

	name := args[0]
	c := Get(name)
	if c == nil {
		return fmt.Errorf("unknown command: %s", name)
	}

	fmt.Fprintln(os.Stdout, c.Long)
	return nil
}
