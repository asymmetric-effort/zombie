package build

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// buildLibcoffin runs cmake and ninja to produce a static libcoffin library.
// It skips with a warning when the required tools (cmake, ninja, clang++) are
// not available or when the CMakeLists.txt does not contain real build targets.
func buildLibcoffin(root, outDir, _ string) error {
	coffinDir := filepath.Join(root, "libcoffin")
	cmakePath := filepath.Join(coffinDir, "CMakeLists.txt")

	// Check that CMakeLists.txt exists.
	if _, err := os.Stat(cmakePath); os.IsNotExist(err) {
		fmt.Fprintln(os.Stdout, "build: libcoffin: skipping — no CMakeLists.txt")
		return nil
	}

	// Check required tools.
	for _, tool := range []string{"cmake", "ninja", "clang++"} {
		if _, err := exec.LookPath(tool); err != nil {
			fmt.Fprintf(os.Stdout, "build: libcoffin: skipping — %s not found\n", tool)
			return nil
		}
	}

	// Check whether CMakeLists.txt has real targets (add_library or add_executable).
	data, err := os.ReadFile(cmakePath)
	if err != nil {
		return fmt.Errorf("reading CMakeLists.txt: %w", err)
	}
	if !hasRealTargets(data) {
		fmt.Fprintln(os.Stdout, "build: libcoffin: skipping — no real build targets in CMakeLists.txt")
		return nil
	}

	buildDir := filepath.Join(outDir, "libcoffin")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return fmt.Errorf("creating libcoffin build directory: %w", err)
	}

	// Configure with CMake.
	configure := exec.Command("cmake",
		"-S", coffinDir,
		"-B", buildDir,
		"-G", "Ninja",
		"-DCMAKE_CXX_COMPILER=clang++",
		"-DCMAKE_BUILD_TYPE=Release",
	)
	configure.Stdout = os.Stdout
	configure.Stderr = os.Stderr
	if err := configure.Run(); err != nil {
		return fmt.Errorf("cmake configure: %w", err)
	}

	// Build with Ninja.
	build := exec.Command("ninja", "-C", buildDir)
	build.Stdout = os.Stdout
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("ninja build: %w", err)
	}

	return nil
}

// hasRealTargets returns true if the CMakeLists.txt content contains
// add_library or add_executable directives.
func hasRealTargets(data []byte) bool {
	for i := 0; i < len(data); i++ {
		if data[i] == 'a' || data[i] == 'A' {
			remaining := data[i:]
			if matchPrefix(remaining, []byte("add_library")) ||
				matchPrefix(remaining, []byte("add_executable")) ||
				matchPrefix(remaining, []byte("ADD_LIBRARY")) ||
				matchPrefix(remaining, []byte("ADD_EXECUTABLE")) {
				return true
			}
		}
	}
	return false
}

// matchPrefix returns true if data starts with prefix (case-sensitive).
func matchPrefix(data, prefix []byte) bool {
	if len(data) < len(prefix) {
		return false
	}
	for i, b := range prefix {
		if data[i] != b {
			return false
		}
	}
	return true
}
