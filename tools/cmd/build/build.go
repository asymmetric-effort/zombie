// Package build implements the build subcommand, which builds all project
// deliverables in order: libcoffin, service binaries, OCI container layouts,
// zombied, and the CLI.  It stops on first failure and reports compiler output.
package build

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// BuildCmdRunner executes an external command and returns any error.
type BuildCmdRunner func(dir string, env []string, name string, args ...string) error

// defaultBuildCmdRunner runs the command via exec.Command.
func defaultBuildCmdRunner(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stdout = os.Stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %s", err, stderr.String())
	}
	return nil
}

// buildCmdRunner is the runner used by all build steps.
var buildCmdRunner BuildCmdRunner = defaultBuildCmdRunner

// LookPathFunc checks whether a program exists in PATH.
type LookPathFunc func(name string) (string, error)

// buildLookPath is used to check for required tools.
var buildLookPath LookPathFunc = exec.LookPath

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
