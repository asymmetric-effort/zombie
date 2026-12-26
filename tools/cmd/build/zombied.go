package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ociConfig is a minimal OCI runtime config for a service container.
type ociConfig struct {
	OCIVersion string     `json:"ociVersion"`
	Process    ociProcess `json:"process"`
	Root       ociRoot    `json:"root"`
}

type ociProcess struct {
	Terminal bool     `json:"terminal"`
	Args     []string `json:"args"`
}

type ociRoot struct {
	Path     string `json:"path"`
	Readonly bool   `json:"readonly"`
}

// embedManifest records the embedded OCI bundles for extraction at startup.
type embedManifest struct {
	Services []embedEntry `json:"services"`
}

type embedEntry struct {
	Name       string `json:"name"`
	BinaryHash string `json:"binary_hash"`
	BinarySize int64  `json:"binary_size"`
}

// buildZombied builds the zombied binary. It first packs each service binary
// into a minimal OCI bundle (config.json + rootfs with the binary), then
// generates an embed manifest and builds the zombied binary.
func buildZombied(root, outDir, goarch string) error {
	binDir := filepath.Join(outDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("creating bin directory: %w", err)
	}

	containerDir := filepath.Join(outDir, "containers")
	manifest := embedManifest{}

	for _, svc := range services {
		svcBin := filepath.Join(binDir, svc)
		bundleDir := filepath.Join(containerDir, svc)
		rootfsDir := filepath.Join(bundleDir, "rootfs")

		if err := os.MkdirAll(rootfsDir, 0o755); err != nil {
			return fmt.Errorf("creating rootfs for %s: %w", svc, err)
		}

		binData, err := os.ReadFile(svcBin)
		if err != nil {
			// Binary may not exist yet during early build steps.
			continue
		}

		hash := sha256.Sum256(binData)

		rootfsBin := filepath.Join(rootfsDir, svc)
		if err := os.WriteFile(rootfsBin, binData, 0o755); err != nil {
			return fmt.Errorf("writing rootfs binary for %s: %w", svc, err)
		}

		cfg := ociConfig{
			OCIVersion: "1.0.2",
			Process: ociProcess{
				Terminal: false,
				Args:     []string{"/" + svc},
			},
			Root: ociRoot{
				Path:     "rootfs",
				Readonly: true,
			},
		}
		cfgData, err := json.Marshal(cfg)
		if err != nil {
			return fmt.Errorf("marshaling config for %s: %w", svc, err)
		}
		if err := os.WriteFile(filepath.Join(bundleDir, "config.json"), cfgData, 0o644); err != nil {
			return fmt.Errorf("writing config.json for %s: %w", svc, err)
		}

		manifest.Services = append(manifest.Services, embedEntry{
			Name:       svc,
			BinaryHash: hex.EncodeToString(hash[:]),
			BinarySize: int64(len(binData)),
		})

		fmt.Fprintf(os.Stdout, "build: zombied: packed OCI bundle for %s\n", svc)
	}

	if len(manifest.Services) > 0 {
		manifestData, err := json.Marshal(manifest)
		if err != nil {
			return fmt.Errorf("marshaling embed manifest: %w", err)
		}
		manifestPath := filepath.Join(containerDir, "manifest.json")
		if err := os.WriteFile(manifestPath, manifestData, 0o644); err != nil {
			return fmt.Errorf("writing embed manifest: %w", err)
		}
	}

	output := filepath.Join(binDir, "zombied")
	pkg := "./cmd/zombied"

	// If libcoffin.a exists, build with cgo enabled for real container isolation.
	libcoffinPath := filepath.Join(root, "libcoffin", "build", "lib", "libcoffin.a")
	var env []string
	var args []string
	if _, statErr := os.Stat(libcoffinPath); statErr == nil {
		fmt.Fprintln(os.Stdout, "build: zombied: using libcoffin (cgo enabled)")
		includeDir := filepath.Join(root, "libcoffin", "include")
		libDir := filepath.Dir(libcoffinPath)
		env = []string{
			"CGO_ENABLED=1",
			"GOOS=linux",
			"GOARCH=" + goarch,
			fmt.Sprintf("CGO_CFLAGS=-I%s", includeDir),
			fmt.Sprintf("CGO_LDFLAGS=-L%s -lcoffin -lc++ -lc++abi -lm", libDir),
		}
		args = []string{"build", "-tags", "cgo_coffin", "-o", output, pkg}
	} else {
		fmt.Fprintln(os.Stdout, "build: zombied: libcoffin not found, using process runtime (cgo disabled)")
		env = []string{"CGO_ENABLED=0", "GOOS=linux", "GOARCH=" + goarch}
		args = []string{"build", "-o", output, "-ldflags", `-extldflags "-static"`, pkg}
	}
	err := buildCmdRunner(root, env, "go", args...)
	if err != nil {
		return fmt.Errorf("building zombied: %w", err)
	}

	fmt.Fprintln(os.Stdout, "build: zombied: built successfully")
	return nil
}
