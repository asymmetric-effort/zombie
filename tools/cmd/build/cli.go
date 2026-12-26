package build

import (
	"fmt"
	"path/filepath"
)

// buildCLI builds the zombie CLI binary.
func buildCLI(root, outDir, goarch string) error {
	if err := goBuild(root, filepath.Join(outDir, binName, "zombie"), goarch, "./cmd/zombie"); err != nil {
		return fmt.Errorf("building the zombie CLI: %w", err)
	}
	return nil
}
