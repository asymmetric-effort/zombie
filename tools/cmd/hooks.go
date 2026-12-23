package cmd

import (
	"os"
	"path/filepath"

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
	// Find the repository root by looking for go.mod.
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return os.ErrNotExist
		}
		dir = parent
	}

	return hooks.Run(dir)
}
