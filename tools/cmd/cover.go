package cmd

import (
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
	dir, err := findRootFunc()
	if err != nil {
		return err
	}
	return cover.Run(dir)
}
