package cmd

import (
	"fmt"

	"github.com/asymmetric-effort/zombie/tools/cmd/changes"
)

func init() {
	Register(&Command{
		Name:  "changes",
		Short: "Select CI stages needed for a change",
		Long:  "Usage: go run ./tools changes <commit>\n\nAnalyzes the given commit to determine which CI stages\nand files are affected, selecting the minimum set of\nstages needed.",
		Run:   runChanges,
	})
}

// runChanges discovers the repository root and delegates to the changes package.
func runChanges(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: go run ./tools changes <commit>")
	}

	commit := args[0]

	dir, err := findRootFunc()
	if err != nil {
		return err
	}

	return changes.Run(dir, commit)
}
