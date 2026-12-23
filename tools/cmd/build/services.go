package build

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// services is the list of service binaries to build.
var services = []string{
	"zombie-edge",
	"zombie-cron",
	"zombie-cfg",
	"zombie-hub",
	"zombie-logs",
	"zombie-stats",
}

// buildServices builds each service as a static Go binary.
func buildServices(root, outDir, goarch string) error {
	binDir := filepath.Join(outDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("creating bin directory: %w", err)
	}

	for _, svc := range services {
		fmt.Fprintf(os.Stdout, "build: services: building %s\n", svc)
		output := filepath.Join(binDir, svc)
		pkg := "./cmd/" + svc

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
			return fmt.Errorf("building %s: %w", svc, err)
		}
	}

	return nil
}
