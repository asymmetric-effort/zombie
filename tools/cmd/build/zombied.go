package build

import (
	"fmt"
	"os"
	"os/exec"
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
		return fmt.Errorf("building zombied: %w", err)
	}

	fmt.Fprintln(os.Stdout, "build: zombied: built successfully")
	return nil
}
