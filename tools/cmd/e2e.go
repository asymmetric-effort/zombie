package cmd

import (
	"os"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/tools/cmd/e2e"
)

func init() {
	Register(&Command{
		Name:  "e2e",
		Short: "Run end-to-end tests",
		Long:  "Usage: go run ./tools e2e\n\nRuns end-to-end tests against built binaries.",
		Run:   runE2E,
	})
}

// runE2E discovers the repository root and delegates to the e2e package.
func runE2E(_ []string) error {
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
	return e2e.Run(dir)
}
