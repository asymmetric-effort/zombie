package cmd

import (
	"os"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/tools/cmd/cover"
)

func init() {
	Register(&Command{
		Name:  "cover",
		Short: "Run tests with coverage enforcement",
		Long:  "Usage: go run ./tools cover\n\nRuns tests with coverage measurement. Fails if Go or C++\ncoverage falls below 98%%.",
		Run:   runCover,
	})
}

// runCover discovers the repository root and delegates to the cover package.
func runCover(_ []string) error {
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
	return cover.Run(dir)
}
