package build

import (
	"bytes"
	"debug/elf"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/internal/bundles"
	"github.com/asymmetric-effort/zombie/internal/launcher"
)

// errNotStatic indicates a binary that needs a dynamic linker, which a scratch
// container does not have.
var errNotStatic = errors.New("the binary is not statically linked")

// ociConfig is a minimal OCI runtime config for a service container.
type ociConfig struct {
	OCIVersion string     `json:"ociVersion"`
	Process    ociProcess `json:"process"`
	Root       ociRoot    `json:"root"`
}

// ociProcess describes the process of a container.
type ociProcess struct {
	Terminal bool     `json:"terminal"`
	Cwd      string   `json:"cwd"`
	Args     []string `json:"args"`
}

// ociRoot describes the root file system of a container.
type ociRoot struct {
	Path     string `json:"path"`
	Readonly bool   `json:"readonly"`
}

// buildContainers packs the binary of each of the seven services into its own
// OCI bundle, and writes the manifest of the bundles.
func buildContainers(_, outDir, _ string) error {
	containersDir := filepath.Join(outDir, containersName)
	var manifest bundles.Manifest
	for _, service := range launcher.AllServices {
		entry, err := packContainer(containersDir, serviceBinary(outDir, service), service)
		if err != nil {
			return fmt.Errorf("packing the container of %s: %w", service, err)
		}
		manifest.Services = append(manifest.Services, entry)
		fmt.Fprintf(buildStdout, "build: containers: packed %s\n", service)
	}
	return writeJSON(filepath.Join(containersDir, bundles.ManifestName), manifest)
}

// packContainer writes the bundle of one service: a config.json file and a
// root file system that has only the binary.
func packContainer(containersDir, binaryPath string, service launcher.ServiceName) (bundles.Entry, error) {
	binary, err := readStatic(binaryPath)
	if err != nil {
		return bundles.Entry{}, err
	}

	name := string(service)
	bundleDir := filepath.Join(containersDir, name)
	rootfsDir := filepath.Join(bundleDir, bundles.RootfsName)
	if err := os.MkdirAll(rootfsDir, 0o755); err != nil {
		return bundles.Entry{}, err
	}
	if err := os.WriteFile(filepath.Join(rootfsDir, name), binary, 0o755); err != nil {
		return bundles.Entry{}, err
	}

	args := []string{"/" + name}
	if isZombied(service) {
		args = append(args, "runtime")
	}
	config := ociConfig{
		OCIVersion: "1.0.2",
		Process:    ociProcess{Cwd: "/", Args: args},
		Root:       ociRoot{Path: bundles.RootfsName, Readonly: true},
	}
	if err := writeJSON(filepath.Join(bundleDir, bundles.ConfigName), config); err != nil {
		return bundles.Entry{}, err
	}
	return bundles.NewEntry(service, binary), nil
}

// readStatic reads a binary, and returns an error if it is not a static ELF
// binary.
func readStatic(binaryPath string) ([]byte, error) {
	binary, err := os.ReadFile(binaryPath)
	if err != nil {
		return nil, err
	}
	file, err := elf.NewFile(bytes.NewReader(binary))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", binaryPath, err)
	}
	for _, program := range file.Progs {
		if program.Type == elf.PT_INTERP {
			return nil, fmt.Errorf("%s: %w", binaryPath, errNotStatic)
		}
	}
	return binary, nil
}

// writeJSON writes value to a file as JSON.
func writeJSON(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
