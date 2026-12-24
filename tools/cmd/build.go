package cmd

import (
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
	dir, err := findRootFunc()
	if err != nil {
		return err
	}
	return build.Run(dir)
}
