package build

import (
	"fmt"
	"os"
	"path/filepath"
)

// libcoffinTools has the programs that the build of libcoffin and of the cgo
// code that calls it needs.
var libcoffinTools = []string{"cmake", "ninja", "clang", "clang++"}

// buildLibcoffin runs CMake and Ninja to produce the static libcoffin library.
// It fails if a tool or the source is missing: a build without libcoffin has
// no container isolation.
func buildLibcoffin(root, outDir, _ string) error {
	if buildGOOS != "linux" {
		return fmt.Errorf("libcoffin uses Linux system calls and can only be built on Linux, not on %s", buildGOOS)
	}
	for _, tool := range libcoffinTools {
		if _, err := buildLookPath(tool); err != nil {
			return fmt.Errorf("a required tool is missing: %w", err)
		}
	}

	sourceDir := filepath.Join(root, "libcoffin")
	buildDir := filepath.Join(outDir, libcoffinName)
	err := buildCmdRunner(root, nil, "cmake", "-S", sourceDir, "-B", buildDir, "-G", "Ninja",
		"-DCMAKE_CXX_COMPILER=clang++", "-DCMAKE_BUILD_TYPE=Release")
	if err != nil {
		return fmt.Errorf("cmake configure: %w", err)
	}
	if err := buildCmdRunner(root, nil, "ninja", "-C", buildDir); err != nil {
		return fmt.Errorf("ninja build: %w", err)
	}
	return checkLibcoffin(outDir)
}

// checkLibcoffin returns an error if the static library does not exist.
func checkLibcoffin(outDir string) error {
	library := filepath.Join(outDir, libcoffinName, "libcoffin.a")
	if _, err := os.Stat(library); err != nil {
		return fmt.Errorf("the libcoffin static library is missing: %w", err)
	}
	return nil
}
