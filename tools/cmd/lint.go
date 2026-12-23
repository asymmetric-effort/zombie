package cmd

import (
	"os"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/tools/cmd/lint"
)

func init() {
	Register(&Command{
		Name:  "lint",
		Short: "Run all linters",
		Long:  "Usage: go run ./tools lint\n\nRuns all linters: Go, C++, CMake, protobuf, YAML, JSON,\nMarkdown, workflows, restrictions, and licenses.",
		Run:   runLint,
	})
}

// runLint discovers the repository root and delegates to the lint package.
func runLint(_ []string) error {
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
	return lint.Run(dir)
}
