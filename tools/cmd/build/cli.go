package build

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// buildCLI builds the zombie CLI binary.
func buildCLI(root, outDir, goarch string) error {
	binDir := filepath.Join(outDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("creating bin directory: %w", err)
	}

	output := filepath.Join(binDir, "zombie")
	pkg := "./cmd/zombie"

	cmd := exec.Command("go", "build",
		"-o", output,
		"-ldflags", `-extldflags "-static"`,
		pkg,
	)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS=linux",
		"GOARCH="+goarch,
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("building zombie CLI: %w", err)
	}

	fmt.Fprintln(os.Stdout, "build: cli: built successfully")
	return nil
}
