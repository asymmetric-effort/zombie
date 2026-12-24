package build

import (
	"fmt"
	"os"
	"path/filepath"
)

// buildZombied builds the zombied binary.  When libcoffin is ready this will
// link the static library and embed the service containers.  For now it
// performs a regular static Go build.
func buildZombied(root, outDir, goarch string) error {
	binDir := filepath.Join(outDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("creating bin directory: %w", err)
	}

	output := filepath.Join(binDir, "zombied")
	pkg := "./cmd/zombied"
	env := []string{"CGO_ENABLED=0", "GOOS=linux", "GOARCH=" + goarch}
	err := buildCmdRunner(root, env, "go", "build", "-o", output, "-ldflags", `-extldflags "-static"`, pkg)
	if err != nil {
		return fmt.Errorf("building zombied: %w", err)
	}

	fmt.Fprintln(os.Stdout, "build: zombied: built successfully")
	return nil
}
