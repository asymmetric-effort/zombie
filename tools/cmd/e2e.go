package cmd

import (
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
	dir, err := findRootFunc()
	if err != nil {
		return err
	}
	return e2e.Run(dir)
}
