// Package build implements the build subcommand, which builds all project
// deliverables in order: libcoffin, the service binaries, the service
// containers, zombied and the CLI. It stops at the first failure. The output
// of each compiler goes directly to the terminal, with its files and lines.
package build

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// errShell indicates an attempt to start a shell, which the project forbids.
var errShell = errors.New("starting a shell is not permitted")

// shells has the names of the programs that the runner refuses to start.
var shells = map[string]bool{
	"sh": true, "ash": true, "bash": true, "csh": true, "dash": true,
	"fish": true, "ksh": true, "tcsh": true, "zsh": true,
}

// buildStdout and buildStderr receive the output of the build and of the
// compilers. Tests replace them to examine the output.
var (
	buildStdout io.Writer = os.Stdout
	buildStderr io.Writer = os.Stderr
)

// BuildCmdRunner executes an external command and returns any error.
type BuildCmdRunner func(dir string, env []string, name string, args ...string) error

// defaultBuildCmdRunner starts the command directly, without a shell.
func defaultBuildCmdRunner(dir string, env []string, name string, args ...string) error {
	if shells[filepath.Base(name)] {
		return fmt.Errorf("%s: %w", name, errShell)
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = buildStdout
	cmd.Stderr = buildStderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// buildCmdRunner is the runner used by all build steps.
var buildCmdRunner BuildCmdRunner = defaultBuildCmdRunner

// LookPathFunc checks whether a program exists in PATH.
type LookPathFunc func(name string) (string, error)

// buildLookPath is used to check for required tools.
var buildLookPath LookPathFunc = exec.LookPath

// buildGOOS is the operating system that the build runs on.
var buildGOOS = runtime.GOOS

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

// Run executes all build steps in order. root is the repository root
// directory. Build output is placed in root/build/. Run first removes the
// output of an earlier build, so a failed build leaves no old binaries.
func Run(root string) error {
	outDir := filepath.Join(root, "build")
	for _, name := range []string{binName, runtimeName, containersName, overlayName} {
		if err := os.RemoveAll(filepath.Join(outDir, name)); err != nil {
			return fmt.Errorf("removing old build output: %w", err)
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("creating build directory: %w", err)
	}

	for _, s := range steps {
		fmt.Fprintf(buildStdout, "build: %s\n", s.name)
		if err := s.fn(root, outDir, runtime.GOARCH); err != nil {
			return fmt.Errorf("build step %s failed: %w", s.name, err)
		}
	}

	fmt.Fprintln(buildStdout, "build: all steps completed")
	return nil
}
