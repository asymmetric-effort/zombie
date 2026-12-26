package build

import (
	"bytes"
	"fmt"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/internal/launcher"
)

// serviceBinary returns the path of the binary for the container of a service.
// The binary for the zombied container is not the zombied deliverable, which
// has the containers embedded and so cannot be in one of them.
func serviceBinary(outDir string, service launcher.ServiceName) string {
	if isZombied(service) {
		return filepath.Join(outDir, runtimeName, string(service))
	}
	return filepath.Join(outDir, binName, string(service))
}

// isZombied reports whether service is zombied.
func isZombied(service launcher.ServiceName) bool {
	return bytes.Equal(service, launcher.ServiceZombied)
}

// buildServices builds the static Go binaries of the seven services.
func buildServices(root, outDir, goarch string) error {
	for _, service := range launcher.AllServices {
		fmt.Fprintf(buildStdout, "build: services: building %s\n", service)
		output := serviceBinary(outDir, service)
		var err error
		if isZombied(service) {
			err = goBuildZombied(root, outDir, output, goarch, "")
		} else {
			err = goBuild(root, output, goarch, "./cmd/"+string(service))
		}
		if err != nil {
			return fmt.Errorf("building %s: %w", service, err)
		}
	}
	return nil
}
