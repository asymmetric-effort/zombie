package build

import (
	"fmt"
	"os"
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
	env := []string{"CGO_ENABLED=0", "GOOS=linux", "GOARCH=" + goarch}
	err := buildCmdRunner(root, env, "go", "build", "-o", output, "-ldflags", `-extldflags "-static"`, pkg)
	if err != nil {
		return fmt.Errorf("building zombie CLI: %w", err)
	}

	fmt.Fprintln(os.Stdout, "build: cli: built successfully")
	return nil
}
