package build

import (
	"bytes"
	"debug/elf"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/asymmetric-effort/zombie/internal/bundles"
	"github.com/asymmetric-effort/zombie/internal/launcher"
)

// copySource copies the repository, without its build output, so a test can
// change the source.
func copySource(t *testing.T) string {
	t.Helper()
	source, err := filepath.Abs("../../..")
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

// replaceFile changes a file until the end of the test. Nil data removes it.
func replaceFile(t *testing.T, path string, data []byte) {
	t.Helper()
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.WriteFile(path, original, info.Mode().Perm()); err != nil {
			t.Error(err)
		}
	})
	if data == nil {
		err = os.Remove(path)
	} else {
		err = os.WriteFile(path, data, info.Mode().Perm())
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestIntegrationBuild runs the real compilers on a copy of the repository.
// It needs CMake, Ninja, Clang and libc++, and fails without them.
func TestIntegrationBuild(t *testing.T) {
	root := copySource(t)
	outDir := filepath.Join(root, "build")
	output := captureOutput(t)
	if err := Run(root); err != nil {
		t.Fatalf("the build of valid source failed: %v\n%s", err, output)
	}
	arch := buildArch(t)

	t.Run("libcoffin is a static library", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(outDir, "libcoffin", "libcoffin.a"))
		if err != nil || !bytes.HasPrefix(data, []byte("!<arch>\n")) {
			t.Errorf("libcoffin.a is not an archive: %v", err)
		}
	})
	t.Run("seven static service binaries", func(t *testing.T) {
		if len(launcher.AllServices) != 7 {
			t.Fatalf("%d services, want 7", len(launcher.AllServices))
		}
		for _, service := range launcher.AllServices {
			if _, err := readStatic(serviceBinary(outDir, service)); err != nil {
				t.Error(err)
			}
		}
	})
	t.Run("zombied links libcoffin", func(t *testing.T) {
		zombied := filepath.Join(outDir, "bin", "zombied")
		if _, err := readStatic(zombied); err != nil {
			t.Error(err)
		}
		if !definesFunction(t, zombied, "coffin_create") {
			t.Error("zombied does not contain coffin_create")
		}
	})
	t.Run("zombied embeds the containers", func(t *testing.T) {
		dir := t.TempDir()
		command := exec.Command(filepath.Join(outDir, "bin", "zombied"), "start", "--bundle-dir", dir)
		if text, err := command.CombinedOutput(); err != nil {
			t.Fatalf("zombied start: %v\n%s", err, text)
		}
		for _, service := range launcher.AllServices {
			name := string(service)
			want, err := os.ReadFile(serviceBinary(outDir, service))
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, name, bundles.RootfsName, name))
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("the embedded binary of %s differs from the built one: %v", name, err)
			}
		}
	})
	t.Run("CLI runs", func(t *testing.T) {
		if text, err := exec.Command(filepath.Join(outDir, "bin", "zombie"), "--help").CombinedOutput(); err != nil {
			t.Errorf("zombie --help: %v\n%s", err, text)
		}
	})

	syntaxError := []byte("this is not valid source\n")
	failures := []struct {
		name string
		file string
		data []byte
		step func(root, outDir, goarch string) error
		want string
	}{
		{"C++ syntax error", "libcoffin/src/coffin.cpp", syntaxError, buildLibcoffin, `coffin\.cpp:1:\d+: error`},
		{"service syntax error", "cmd/zombie-hub/main.go", syntaxError, buildServices, `zombie-hub/main\.go:1:\d+: `},
		{"missing service source", "cmd/zombie-hub/main.go", nil, buildServices, `building zombie-hub`},
		{"missing service binary", "build/bin/zombie-hub", nil, buildContainers, `bin/zombie-hub: no such file`},
		{"missing libcoffin", "build/libcoffin/libcoffin.a", nil, buildZombied, `libcoffin\.a: no such file`},
		{"missing container", "build/containers/zombie-hub/config.json", nil, buildZombied, `zombie-hub/config\.json`},
		{"CLI syntax error", "cmd/zombie/main.go", syntaxError, buildCLI, `zombie/main\.go:1:\d+: `},
	}
	for _, test := range failures {
		t.Run(test.name, func(t *testing.T) {
			replaceFile(t, filepath.Join(root, test.file), test.data)
			output.Reset()
			err := test.step(root, outDir, arch)
			if err == nil {
				t.Fatalf("the step succeeded\n%s", output)
			}
			if text := output.String() + err.Error(); !regexp.MustCompile(test.want).MatchString(text) {
				t.Errorf("the output does not match %q:\n%s", test.want, text)
			}
		})
	}

	t.Run("a changed libcoffin is linked again", func(t *testing.T) {
		source := filepath.Join(root, "libcoffin", "src", "coffin.cpp")
		data, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		marker := "coffin_relink_marker"
		changed := strings.Replace(string(data), "int coffin_create(",
			"__attribute__((used)) void "+marker+"() {}\n\nint coffin_create(", 1)
		replaceFile(t, source, []byte(changed))
		output.Reset()
		if err := buildLibcoffin(root, outDir, arch); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		if err := buildZombied(root, outDir, arch); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		if !definesFunction(t, filepath.Join(outDir, "bin", "zombied"), marker) {
			t.Error("zombied still has the old libcoffin")
		}
	})
}

// buildArch returns the architecture that Run builds for.
func buildArch(t *testing.T) string {
	t.Helper()
	text, err := exec.Command("go", "env", "GOHOSTARCH").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(text))
}

// definesFunction reports whether a binary contains a function.
func definesFunction(t *testing.T, path, name string) bool {
	t.Helper()
	file, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	symbols, err := file.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range symbols {
		if symbol.Name == name && symbol.Section != elf.SHN_UNDEF {
			return true
		}
	}
	return false
}
