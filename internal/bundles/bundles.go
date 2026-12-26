// Package bundles holds the OCI bundles of the seven service containers that
// are embedded in the zombied binary, and extracts them to the host.
//
// "go run ./tools build" embeds the bundles with the embed_bundles build tag.
// A binary that is built without this tag has no bundles, and Extract returns
// ErrNotEmbedded.
package bundles

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/internal/launcher"
)

// Names of the files in the embedded file system and in each bundle.
const (
	// ManifestName is the name of the manifest at the top of the bundles.
	ManifestName = "manifest.json"
	// ConfigName is the name of the OCI runtime configuration in a bundle.
	ConfigName = "config.json"
	// RootfsName is the name of the root file system directory in a bundle.
	RootfsName = "rootfs"
)

// Error values returned by this package.
var (
	// ErrNotEmbedded indicates that this binary was built without bundles.
	ErrNotEmbedded = errors.New("bundles: this binary has no embedded service containers, build it with 'go run ./tools build'")
	// ErrInvalid indicates that the embedded bundles are incomplete or damaged.
	ErrInvalid = errors.New("bundles: invalid embedded bundles")
)

// Manifest lists the embedded bundles.
type Manifest struct {
	Services []Entry `json:"services"`
}

// Entry describes the bundle of one service. The JSON form needs strings.
type Entry struct {
	Name       string `json:"name"`
	BinaryHash string `json:"binary_hash"`
	BinarySize int64  `json:"binary_size"`
}

// NewEntry returns the manifest entry for a service and its binary.
func NewEntry(name launcher.ServiceName, binary []byte) Entry {
	sum := sha256.Sum256(binary)
	return Entry{
		Name:       string(name),
		BinaryHash: hex.EncodeToString(sum[:]),
		BinarySize: int64(len(binary)),
	}
}

// Extract writes the bundle of each of the seven services to a directory with
// the name of the service in dir. It replaces the bundles of an earlier
// version. It checks every binary against the manifest before it writes it.
func Extract(dir []byte) error {
	files, err := embedded()
	if err != nil {
		return err
	}
	return extract(files, string(dir))
}

// extract writes the bundles in files to dir.
func extract(files fs.FS, dir string) error {
	entries, err := readManifest(files)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("bundles: creating the bundle directory: %w", err)
	}
	for _, name := range launcher.AllServices {
		entry, ok := entries[string(name)]
		if !ok {
			return fmt.Errorf("%w: no bundle for %s", ErrInvalid, name)
		}
		if err := extractOne(files, dir, name, entry); err != nil {
			return err
		}
	}
	return nil
}

// readManifest reads the manifest and returns its entries by service name.
func readManifest(files fs.FS) (map[string]Entry, error) {
	data, err := fs.ReadFile(files, ManifestName)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, ManifestName, err)
	}
	entries := make(map[string]Entry, len(manifest.Services))
	for _, entry := range manifest.Services {
		entries[entry.Name] = entry
	}
	return entries, nil
}

// extractOne writes one bundle. It writes to a temporary directory and then
// renames it, so a failure does not leave a partial bundle.
func extractOne(files fs.FS, dir string, name launcher.ServiceName, entry Entry) error {
	service := string(name)
	config, err := fs.ReadFile(files, path.Join(service, ConfigName))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	binary, err := fs.ReadFile(files, path.Join(service, RootfsName, service))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if NewEntry(name, binary) != entry {
		return fmt.Errorf("%w: the binary of %s does not match the manifest", ErrInvalid, service)
	}

	tmp, err := os.MkdirTemp(dir, "."+service+"-")
	if err != nil {
		return fmt.Errorf("bundles: extracting %s: %w", service, err)
	}
	defer os.RemoveAll(tmp)

	target := filepath.Join(dir, service)
	err = errors.Join(
		os.Chmod(tmp, 0o755),
		os.Mkdir(filepath.Join(tmp, RootfsName), 0o755),
		os.WriteFile(filepath.Join(tmp, ConfigName), config, 0o644),
		os.WriteFile(filepath.Join(tmp, RootfsName, service), binary, 0o755),
		os.RemoveAll(target),
	)
	if err == nil {
		err = os.Rename(tmp, target)
	}
	if err != nil {
		return fmt.Errorf("bundles: extracting %s: %w", service, err)
	}
	return nil
}
