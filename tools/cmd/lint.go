package cmd

import (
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
	dir, err := findRootFunc()
	if err != nil {
		return err
	}
	return lint.Run(dir)
}
