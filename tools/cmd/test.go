package cmd

import (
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
	dir, err := findRootFunc()
	if err != nil {
		return err
	}
	return testpkg.Run(dir)
}
