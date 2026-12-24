// Package hooks implements the hooks subcommand, which compiles and installs
// the pre-commit hook binary into .git/hooks/pre-commit.
package hooks

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// CmdRunner executes an external command.
type CmdRunner func(dir string, name string, args ...string) error

// defaultCmdRunner runs the command via exec.Command.
func defaultCmdRunner(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// hooksCmdRunner is the runner used by the hooks command.
// Tests replace this with a mock.
var hooksCmdRunner CmdRunner = defaultCmdRunner

// Run builds the pre-commit hook from tools/hooks/precommit/main.go and
// installs it at .git/hooks/pre-commit as a compiled binary.
func Run(root string) error {
	hookDir := filepath.Join(root, ".git", "hooks")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		return fmt.Errorf("creating hooks directory: %w", err)
	}

	dst := filepath.Join(hookDir, "pre-commit")
	src := "./tools/hooks/precommit"

	if err := hooksCmdRunner(root, "go", "build", "-o", dst, src); err != nil {
		return fmt.Errorf("building pre-commit hook: %w", err)
	}

	fmt.Fprintf(os.Stdout, "hooks: installed pre-commit hook at %s\n", dst)
	return nil
}
