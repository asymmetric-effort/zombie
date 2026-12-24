package cmd

import (
	"github.com/asymmetric-effort/zombie/tools/cmd/hooks"
)

func init() {
	Register(&Command{
		Name:  "hooks",
		Short: "Install pre-commit hook",
		Long:  "Usage: go run ./tools hooks\n\nInstalls a pre-commit hook as a compiled Go binary\n(not a shell script).",
		Run:   runHooks,
	})
}

// runHooks discovers the repository root and delegates to the hooks package.
func runHooks(_ []string) error {
	dir, err := findRootFunc()
	if err != nil {
		return err
	}

	return hooks.Run(dir)
}
