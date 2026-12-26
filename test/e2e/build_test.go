//go:build e2e

package e2e

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// copyRepository copies the repository without its build output.
func copyRepository(t *testing.T) string {
	t.Helper()
	source, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	err = filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if name == "build" || name == ".git" {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(target, name), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(target, name), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return target
}

// runBuild runs "go run ./tools build" in root.
func runBuild(root string) ([]byte, error) {
	command := exec.Command("go", "run", "./tools", "build")
	command.Dir = root
	return command.CombinedOutput()
}

// TestBuildSucceeds verifies that valid source gives a zero exit code and all
// outputs.
func TestBuildSucceeds(t *testing.T) {
	t.Parallel()
	root := copyRepository(t)
	if output, err := runBuild(root); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	outputs := []string{"bin/zombied", "bin/zombie", "libcoffin/libcoffin.a", "containers/manifest.json"}
	for _, service := range []string{
		"zombied", "zombie-edge", "zombie-cron", "zombie-cfg", "zombie-hub", "zombie-logs", "zombie-stats",
	} {
		outputs = append(outputs, "containers/"+service+"/config.json", "containers/"+service+"/rootfs/"+service)
	}
	for _, output := range outputs {
		if _, err := os.Stat(filepath.Join(root, "build", output)); err != nil {
			t.Error(err)
		}
	}
}

// TestBuildFails verifies that a syntax error gives a non-zero exit code, the
// file and line of the error, and no zombied binary.
func TestBuildFails(t *testing.T) {
	t.Parallel()
	root := copyRepository(t)
	source := filepath.Join(root, "libcoffin", "src", "coffin.cpp")
	if err := os.WriteFile(source, []byte("this is not valid source\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := runBuild(root)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() == 0 {
		t.Fatalf("error = %v, want a non-zero exit code\n%s", err, output)
	}
	if !regexp.MustCompile(`coffin\.cpp:1:\d+: error`).Match(output) {
		t.Errorf("the output has no file and line:\n%s", output)
	}
	if _, err := os.Stat(filepath.Join(root, "build", "bin", "zombied")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the failed build left a zombied binary: %v", err)
	}
}
