package cmd

import (
	"os"
	"path/filepath"

	testpkg "github.com/asymmetric-effort/zombie/tools/cmd/test"
)

func init() {
	Register(&Command{
		Name:  "test",
		Short: "Run unit and integration tests",
		Long:  "Usage: go run ./tools test\n\nRuns unit and integration tests for Go and C++ (GoogleTest).",
		Run:   runTest,
	})
}

// runTest discovers the repository root and delegates to the test package.
func runTest(_ []string) error {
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
	return testpkg.Run(dir)
}
