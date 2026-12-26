package build

import "os"

// Names of the files and directories in the build output directory.
const (
	// binName is the directory of the deliverables and the service binaries.
	binName = "bin"
	// runtimeName is the directory of the zombied binary for its container.
	runtimeName = "runtime"
	// containersName is the directory of the service containers.
	containersName = "containers"
	// overlayName is the file that maps the containers into the source tree.
	overlayName = "overlay.json"
	// libcoffinName is the CMake build directory of libcoffin.
	libcoffinName = "libcoffin"
)

// goBuild builds pkg as a static Linux binary without cgo.
func goBuild(root, output, goarch, pkg string) error {
	env := []string{"CGO_ENABLED=0", "GOOS=linux", "GOARCH=" + goarch}
	return buildCmdRunner(root, env, "go", "build", "-o", output, pkg)
}

// goBuildZombied builds zombied as a static Linux binary with libcoffin linked
// in. internal/coffin has the path of the library. extraTags is empty or
// starts with a comma. The pure Go resolver and user lookup are used, because
// those of glibc do not work in a static binary.
func goBuildZombied(root, outDir, output, goarch, extraTags string, extraArgs ...string) error {
	if err := checkLibcoffin(outDir); err != nil {
		return err
	}
	// The go command does not see a change of the library, and would keep a
	// binary that has the old one.
	if err := os.RemoveAll(output); err != nil {
		return err
	}
	env := []string{"CGO_ENABLED=1", "GOOS=linux", "GOARCH=" + goarch, "CC=clang", "CXX=clang++"}
	args := []string{
		"build", "-o", output,
		"-tags", "cgo_coffin,netgo,osusergo" + extraTags,
		"-ldflags", `-linkmode external -extldflags "-static"`,
	}
	args = append(args, extraArgs...)
	return buildCmdRunner(root, env, "go", append(args, "./cmd/zombied")...)
}
