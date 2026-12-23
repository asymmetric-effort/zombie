// Package build implements the build subcommand, which builds all project
// deliverables in order: libcoffin, service binaries, OCI container layouts,
// zombied, and the CLI.  It stops on first failure and reports compiler output.
package build

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// step describes a single build step in the pipeline.
type step struct {
	name string
	fn   func(root, outDir, goarch string) error
}

// steps is the ordered list of build steps.
var steps = []step{
	{"libcoffin", buildLibcoffin},
	{"services", buildServices},
	{"containers", buildContainers},
	{"zombied", buildZombied},
	{"cli", buildCLI},
}

// Run executes all build steps in order.  root is the repository root
// directory.  Build output is placed in root/build/.
func Run(root string) error {
	goarch := runtime.GOARCH
	outDir := filepath.Join(root, "build")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("creating build directory: %w", err)
	}

	for _, s := range steps {
		fmt.Fprintf(os.Stdout, "build: %s\n", s.name)
		if err := s.fn(root, outDir, goarch); err != nil {
			return fmt.Errorf("build step %s failed: %w", s.name, err)
		}
	}

	fmt.Fprintln(os.Stdout, "build: all steps completed")
	return nil
}
