package build

import (
	"fmt"
	"os"
	"path/filepath"
)

// buildContainers creates an OCI container layout directory for each service
// binary.  This is a placeholder that sets up the directory structure; real
// OCI image packing will be added when container support is implemented.
func buildContainers(_, outDir, _ string) error {
	binDir := filepath.Join(outDir, "bin")
	containerDir := filepath.Join(outDir, "containers")

	for _, svc := range services {
		// Verify the service binary exists.
		binPath := filepath.Join(binDir, svc)
		if _, err := os.Stat(binPath); os.IsNotExist(err) {
			return fmt.Errorf("service binary not found: %s", binPath)
		}

		// Create the OCI layout directory structure.
		layoutDir := filepath.Join(containerDir, svc)
		for _, sub := range []string{"blobs/sha256", "refs"} {
			dir := filepath.Join(layoutDir, sub)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("creating container layout for %s: %w", svc, err)
			}
		}

		// Write the OCI layout marker file.
		layoutFile := filepath.Join(layoutDir, "oci-layout")
		content := []byte(`{"imageLayoutVersion":"1.0.0"}`)
		if err := os.WriteFile(layoutFile, content, 0o644); err != nil {
			return fmt.Errorf("writing oci-layout for %s: %w", svc, err)
		}

		fmt.Fprintf(os.Stdout, "build: containers: created layout for %s\n", svc)
	}

	return nil
}
