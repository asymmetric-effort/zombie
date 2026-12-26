package build

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/internal/bundles"
	"github.com/asymmetric-effort/zombie/internal/launcher"
)

// embedDir is the directory that internal/bundles embeds. It exists only in
// the overlay.
const embedDir = "internal/bundles/data"

// overlay is the JSON file format of "go build -overlay". Relative paths start
// at the directory that the go command runs in, which is the repository root.
type overlay struct {
	Replace map[string]string
}

// buildZombied builds the zombied deliverable, with libcoffin linked in and
// the seven service containers embedded.
func buildZombied(root, outDir, goarch string) error {
	files, err := containerOverlay(outDir)
	if err != nil {
		return fmt.Errorf("finding the service containers: %w", err)
	}
	overlayPath := filepath.Join(outDir, overlayName)
	if err := writeJSON(overlayPath, files); err != nil {
		return fmt.Errorf("writing the overlay: %w", err)
	}
	output := filepath.Join(outDir, binName, "zombied")
	if err := goBuildZombied(root, outDir, output, goarch, ",embed_bundles", "-overlay", overlayPath); err != nil {
		return fmt.Errorf("building zombied: %w", err)
	}
	_, err = readStatic(output)
	return err
}

// containerOverlay maps the files of the containers into embedDir. It returns
// an error if a file does not exist, because the go command ignores this and
// would embed the other files only.
func containerOverlay(outDir string) (overlay, error) {
	files := []string{bundles.ManifestName}
	for _, service := range launcher.AllServices {
		name := string(service)
		files = append(files, path.Join(name, bundles.ConfigName), path.Join(name, bundles.RootfsName, name))
	}
	replace := make(map[string]string, len(files))
	for _, file := range files {
		if _, err := os.Stat(filepath.Join(outDir, containersName, filepath.FromSlash(file))); err != nil {
			return overlay{}, err
		}
		replace[path.Join(embedDir, file)] = path.Join("build", containersName, file)
	}
	return overlay{Replace: replace}, nil
}
