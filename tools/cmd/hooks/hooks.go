// Package hooks implements the hooks subcommand, which compiles and installs
// the pre-commit hook binary into .git/hooks/pre-commit.
package hooks

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Run builds the pre-commit hook from tools/hooks/precommit/main.go and
// installs it at .git/hooks/pre-commit as a compiled binary.
func Run(root string) error {
	hookDir := filepath.Join(root, ".git", "hooks")
	if err := os.MkdirAll(hookDir, 0o755); err != nil {
		return fmt.Errorf("creating hooks directory: %w", err)
	}

	dst := filepath.Join(hookDir, "pre-commit")
	src := "./tools/hooks/precommit"

	cmd := exec.Command("go", "build", "-o", dst, src)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("building pre-commit hook: %w", err)
	}

	fmt.Fprintf(os.Stdout, "hooks: installed pre-commit hook at %s\n", dst)
	return nil
}
