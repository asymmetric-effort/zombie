package cmd

import (
	"os"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/tools/cmd/build"
)

func init() {
	Register(&Command{
		Name:  "build",
		Short: "Build all binaries and containers",
		Long:  "Usage: go run ./tools build\n\nBuilds libcoffin (static), service binaries, containers,\nzombied, and the CLI.",
		Run:   runBuild,
	})
}

// runBuild discovers the repository root and delegates to the build package.
func runBuild(_ []string) error {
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
	return build.Run(dir)
}
