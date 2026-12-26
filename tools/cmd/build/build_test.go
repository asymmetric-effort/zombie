package build

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/asymmetric-effort/zombie/internal/bundles"
	"github.com/asymmetric-effort/zombie/internal/launcher"
)

// errTest is the error that the test runners return.
var errTest = errors.New("test failure")

// call records one command that a build step started.
type call struct {
	env  []string
	name string
	args []string
}

// recordCalls replaces the command runner. The command with index failAt
// fails; a negative index makes all commands succeed.
func recordCalls(t *testing.T, failAt int) *[]call {
	t.Helper()
	original := buildCmdRunner
	t.Cleanup(func() { buildCmdRunner = original })
	calls := &[]call{}
	buildCmdRunner = func(_ string, env []string, name string, args ...string) error {
		*calls = append(*calls, call{env, name, args})
		if len(*calls)-1 == failAt {
			return errTest
		}
		return nil
	}
	return calls
}

// captureOutput replaces the output of the build with a buffer.
func captureOutput(t *testing.T) *bytes.Buffer {
	t.Helper()
	stdout, stderr := buildStdout, buildStderr
	t.Cleanup(func() { buildStdout, buildStderr = stdout, stderr })
	output := &bytes.Buffer{}
	buildStdout, buildStderr = output, output
	return output
}

// setHost replaces the operating system and the lookup of tools.
func setHost(t *testing.T, goos, missingTool string) {
	t.Helper()
	originalGOOS, originalLookPath := buildGOOS, buildLookPath
	t.Cleanup(func() { buildGOOS, buildLookPath = originalGOOS, originalLookPath })
	buildGOOS = goos
	buildLookPath = func(name string) (string, error) {
		if name == missingTool {
			return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
		}
		return "/usr/bin/" + name, nil
	}
}

// writeFile writes a file and creates its directory.
func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

// writeLibrary puts a stand-in for the static library in outDir.
func writeLibrary(t *testing.T, outDir string) {
	t.Helper()
	writeFile(t, filepath.Join(outDir, libcoffinName, "libcoffin.a"), []byte("library"))
}

// staticBinary returns a small static Linux binary.
func staticBinary(t *testing.T) []byte {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), []byte("module stub\n\ngo 1.27\n"))
	writeFile(t, filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"))
	captureOutput(t)
	output := filepath.Join(dir, "stub")
	if err := goBuild(dir, output, runtime.GOARCH, "."); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// writeServices puts the same binary in outDir for each of the seven services.
func writeServices(t *testing.T, outDir string, binary []byte) {
	t.Helper()
	for _, service := range launcher.AllServices {
		writeFile(t, serviceBinary(outDir, service), binary)
	}
}

// TestStepsOrdering verifies the order of the build steps.
func TestStepsOrdering(t *testing.T) {
	var names []string
	for _, s := range steps {
		names = append(names, s.name)
	}
	want := []string{"libcoffin", "services", "containers", "zombied", "cli"}
	if !slices.Equal(names, want) {
		t.Errorf("steps = %v, want %v", names, want)
	}
}

// TestRunRunsAllSteps verifies that Run executes every step and removes the
// output of an earlier build.
func TestRunRunsAllSteps(t *testing.T) {
	original := steps
	t.Cleanup(func() { steps = original })
	captureOutput(t)
	root := t.TempDir()
	stale := filepath.Join(root, "build", binName, "stale")
	writeFile(t, stale, []byte("old"))
	count := 0
	next := func(_, _, _ string) error { count++; return nil }
	steps = []step{{"one", next}, {"two", next}}
	if err := Run(root); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("%d steps ran, want 2", count)
	}
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the output of the earlier build still exists: %v", err)
	}
}

// TestRunStopsAtFailure verifies that Run stops at the first failed step.
func TestRunStopsAtFailure(t *testing.T) {
	original := steps
	t.Cleanup(func() { steps = original })
	captureOutput(t)
	count := 0
	fail := func(_, _, _ string) error { count++; return errTest }
	steps = []step{{"one", fail}, {"two", fail}}
	if err := Run(t.TempDir()); !errors.Is(err, errTest) {
		t.Errorf("Run() = %v, want the error of the step", err)
	}
	if count != 1 {
		t.Errorf("%d steps ran, want 1", count)
	}
}

// TestRunCannotPrepareOutput verifies the errors for the output directory.
func TestRunCannotPrepareOutput(t *testing.T) {
	root := filepath.Join(t.TempDir(), "file")
	writeFile(t, root, nil)
	if err := Run(root); err == nil {
		t.Error("Run() succeeded although the root is a file")
	}
	root = t.TempDir()
	writeFile(t, filepath.Join(root, "build"), nil)
	if err := Run(root); err == nil {
		t.Error("Run() succeeded although build is a file")
	}
	root = t.TempDir()
	if err := os.Symlink("missing/target", filepath.Join(root, "build")); err != nil {
		t.Fatal(err)
	}
	if err := Run(root); err == nil {
		t.Error("Run() succeeded although build is a broken link")
	}
}

// TestRunnerPassesOutputAndErrors verifies that the real runner passes on the
// output of a command and reports its failure.
func TestRunnerPassesOutputAndErrors(t *testing.T) {
	output := captureOutput(t)
	if err := defaultBuildCmdRunner("", []string{"GOOS=plan9"}, "go", "env", "GOOS"); err != nil {
		t.Fatal(err)
	}
	if output.String() != "plan9\n" {
		t.Errorf("output = %q, want the changed environment", output)
	}
	output.Reset()
	if err := defaultBuildCmdRunner("", nil, "go", "no-such-command"); err == nil {
		t.Error("a failed command returned no error")
	}
	if !strings.Contains(output.String(), "no-such-command") {
		t.Errorf("output = %q, want the error output of the command", output)
	}
}

// TestRunnerRefusesShell verifies that the runner does not start a shell.
func TestRunnerRefusesShell(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "marker")
	for _, shell := range []string{"sh", "/bin/sh", "bash", "zsh"} {
		if err := defaultBuildCmdRunner("", nil, shell, "-c", "echo > "+marker); !errors.Is(err, errShell) {
			t.Errorf("%s: error = %v, want errShell", shell, err)
		}
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Error("the runner started a shell")
	}
}

// TestOnlyRunnerStartsPrograms verifies in the source that exec.Command occurs
// only in the runner, which refuses shells, and that no other way to start a
// program is used.
func TestOnlyRunnerStartsPrograms(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			if path, _ := strconv.Unquote(spec.Path.Value); path == "syscall" || strings.HasPrefix(path, "golang.org/x/sys") {
				t.Errorf("%s imports %s", name, path)
			}
		}
		for _, declaration := range file.Decls {
			ast.Inspect(declaration, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				used := selector.Sel.Name
				if used != "Command" && used != "CommandContext" && used != "StartProcess" && used != "Cmd" {
					return true
				}
				found++
				function, ok := declaration.(*ast.FuncDecl)
				if !ok || function.Name.Name != "defaultBuildCmdRunner" {
					t.Errorf("%s uses %s outside the runner", name, used)
				}
				return true
			})
		}
	}
	if found != 1 {
		t.Errorf("found %d uses, want 1", found)
	}
}

// TestLibcoffinCommands verifies the commands that build libcoffin.
func TestLibcoffinCommands(t *testing.T) {
	setHost(t, "linux", "")
	calls := recordCalls(t, -1)
	outDir := t.TempDir()
	writeLibrary(t, outDir)
	if err := buildLibcoffin("root", outDir, ""); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 2 || (*calls)[0].name != "cmake" || (*calls)[1].name != "ninja" {
		t.Fatalf("commands = %v, want cmake and ninja", *calls)
	}
	for _, arg := range []string{"Ninja", "-DCMAKE_CXX_COMPILER=clang++", filepath.Join("root", "libcoffin")} {
		if !slices.Contains((*calls)[0].args, arg) {
			t.Errorf("cmake arguments %v do not contain %s", (*calls)[0].args, arg)
		}
	}
}

// TestLibcoffinFailures verifies that nothing makes the step skip its work.
func TestLibcoffinFailures(t *testing.T) {
	t.Run("not Linux", func(t *testing.T) {
		setHost(t, "darwin", "")
		calls := recordCalls(t, -1)
		err := buildLibcoffin("", t.TempDir(), "")
		if err == nil || !strings.Contains(err.Error(), "darwin") || len(*calls) != 0 {
			t.Errorf("error = %v after %d commands", err, len(*calls))
		}
	})
	for _, tool := range libcoffinTools {
		t.Run("missing "+tool, func(t *testing.T) {
			setHost(t, "linux", tool)
			calls := recordCalls(t, -1)
			err := buildLibcoffin("", t.TempDir(), "")
			if !errors.Is(err, exec.ErrNotFound) || !strings.Contains(err.Error(), tool) || len(*calls) != 0 {
				t.Errorf("error = %v after %d commands", err, len(*calls))
			}
		})
	}
	for index, name := range []string{"cmake", "ninja"} {
		t.Run(name+" fails", func(t *testing.T) {
			setHost(t, "linux", "")
			recordCalls(t, index)
			err := buildLibcoffin("", t.TempDir(), "")
			if !errors.Is(err, errTest) || !strings.Contains(err.Error(), name) {
				t.Errorf("error = %v", err)
			}
		})
	}
	t.Run("no library produced", func(t *testing.T) {
		setHost(t, "linux", "")
		recordCalls(t, -1)
		if err := buildLibcoffin("", t.TempDir(), ""); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("error = %v, want a missing library", err)
		}
	})
}

// TestServicesBuildsSeven verifies that each service is built, and that only
// zombied uses cgo.
func TestServicesBuildsSeven(t *testing.T) {
	captureOutput(t)
	calls := recordCalls(t, -1)
	outDir := t.TempDir()
	writeLibrary(t, outDir)
	if err := buildServices("", outDir, "arm64"); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 7 {
		t.Fatalf("%d builds, want 7", len(*calls))
	}
	for i, service := range launcher.AllServices {
		c := (*calls)[i]
		if want := "./cmd/" + string(service); c.args[len(c.args)-1] != want {
			t.Errorf("build %d is of %s, want %s", i, c.args[len(c.args)-1], want)
		}
		cgo := "CGO_ENABLED=0"
		if isZombied(service) {
			cgo = "CGO_ENABLED=1"
		}
		if !slices.Contains(c.env, cgo) || !slices.Contains(c.env, "GOARCH=arm64") {
			t.Errorf("environment of %s = %v", service, c.env)
		}
	}
}

// TestServicesFailures verifies that a failed service build is reported.
func TestServicesFailures(t *testing.T) {
	captureOutput(t)
	recordCalls(t, 2)
	err := buildServices("", t.TempDir(), "")
	if !errors.Is(err, errTest) || !strings.Contains(err.Error(), "zombie-cfg") {
		t.Errorf("error = %v, want the failure of zombie-cfg", err)
	}
}

// TestContainersPackSeven verifies the content of each packed container.
func TestContainersPackSeven(t *testing.T) {
	binary := staticBinary(t)
	outDir := t.TempDir()
	writeServices(t, outDir, binary)
	if err := buildContainers("", outDir, ""); err != nil {
		t.Fatal(err)
	}
	var manifest bundles.Manifest
	readJSON(t, filepath.Join(outDir, containersName, bundles.ManifestName), &manifest)
	if len(manifest.Services) != 7 {
		t.Fatalf("the manifest has %d services, want 7", len(manifest.Services))
	}
	for i, service := range launcher.AllServices {
		name := string(service)
		if manifest.Services[i] != bundles.NewEntry(service, binary) {
			t.Errorf("manifest entry of %s = %v", name, manifest.Services[i])
		}
		bundle := filepath.Join(outDir, containersName, name)
		packed, err := os.ReadFile(filepath.Join(bundle, bundles.RootfsName, name))
		if err != nil || !bytes.Equal(packed, binary) {
			t.Errorf("the packed binary of %s differs: %v", name, err)
		}
		var config ociConfig
		readJSON(t, filepath.Join(bundle, bundles.ConfigName), &config)
		want := []string{"/" + name}
		if name == "zombied" {
			want = append(want, "runtime")
		}
		if !slices.Equal(config.Process.Args, want) || config.Process.Cwd != "/" || !config.Root.Readonly {
			t.Errorf("config of %s = %+v", name, config)
		}
	}
}

// readJSON reads a JSON file.
func readJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
	}
}

// TestContainersFailures verifies that a container that cannot be packed
// fails the step.
func TestContainersFailures(t *testing.T) {
	binary := staticBinary(t)
	tests := map[string]func(t *testing.T, outDir string){
		"missing binary": func(t *testing.T, outDir string) {
			if err := os.Remove(serviceBinary(outDir, launcher.ServiceZombieHub)); err != nil {
				t.Fatal(err)
			}
		},
		"not a binary": func(t *testing.T, outDir string) {
			writeFile(t, serviceBinary(outDir, launcher.ServiceZombieHub), []byte("text"))
		},
		"rootfs is a file": func(t *testing.T, outDir string) {
			writeFile(t, filepath.Join(outDir, containersName, "zombie-hub", bundles.RootfsName), nil)
		},
		"binary is a directory": func(t *testing.T, outDir string) {
			writeFile(t, filepath.Join(outDir, containersName, "zombie-hub", bundles.RootfsName, "zombie-hub", "x"), nil)
		},
		"config is a directory": func(t *testing.T, outDir string) {
			writeFile(t, filepath.Join(outDir, containersName, "zombie-hub", bundles.ConfigName, "x"), nil)
		},
	}
	for name, prepare := range tests {
		t.Run(name, func(t *testing.T) {
			outDir := t.TempDir()
			writeServices(t, outDir, binary)
			prepare(t, outDir)
			err := buildContainers("", outDir, "")
			if err == nil || !strings.Contains(err.Error(), "zombie-hub") {
				t.Errorf("error = %v, want a failure of zombie-hub", err)
			}
		})
	}
}

// TestReadStaticRefusesDynamic verifies that a dynamic binary is refused.
func TestReadStaticRefusesDynamic(t *testing.T) {
	binary := staticBinary(t)
	// The type of the first program header is at offset 64 of a 64-bit
	// little-endian ELF file. 3 is PT_INTERP.
	copy(binary[64:], []byte{3, 0, 0, 0})
	path := filepath.Join(t.TempDir(), "dynamic")
	writeFile(t, path, binary)
	if _, err := readStatic(path); !errors.Is(err, errNotStatic) {
		t.Errorf("readStatic() = %v, want errNotStatic", err)
	}
}

// TestWriteJSONRefusesInvalidValue verifies the error for a bad value.
func TestWriteJSONRefusesInvalidValue(t *testing.T) {
	if err := writeJSON(filepath.Join(t.TempDir(), "x"), func() {}); err == nil {
		t.Error("writeJSON() accepted a function")
	}
}

// packedOutput returns an output directory with a library and the containers.
func packedOutput(t *testing.T) string {
	t.Helper()
	outDir := t.TempDir()
	writeLibrary(t, outDir)
	writeServices(t, outDir, staticBinary(t))
	if err := buildContainers("", outDir, ""); err != nil {
		t.Fatal(err)
	}
	return outDir
}

// TestZombiedCommand verifies how the zombied deliverable is built.
func TestZombiedCommand(t *testing.T) {
	outDir := packedOutput(t)
	output := filepath.Join(outDir, binName, "zombied")
	old, binary := []byte("old"), staticBinary(t)
	writeFile(t, output, old)
	calls := recordCalls(t, -1)
	record := buildCmdRunner
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error {
		if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the old binary exists when the compiler starts: %v", err)
		}
		writeFile(t, output, binary)
		return record(dir, env, name, args...)
	}
	if err := buildZombied("", outDir, "arm64"); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("%d commands, want 1", len(*calls))
	}
	args := strings.Join((*calls)[0].args, " ")
	for _, want := range []string{"cgo_coffin", "embed_bundles", `-extldflags "-static"`, "-overlay"} {
		if !strings.Contains(args, want) {
			t.Errorf("arguments %q do not contain %q", args, want)
		}
	}
	var files overlay
	readJSON(t, filepath.Join(outDir, overlayName), &files)
	if len(files.Replace) != 15 {
		t.Errorf("the overlay has %d files, want a manifest and two for each service", len(files.Replace))
	}
}

// TestZombiedFailures verifies that zombied is never built incomplete.
func TestZombiedFailures(t *testing.T) {
	remove := func(t *testing.T, elem ...string) {
		t.Helper()
		if err := os.Remove(filepath.Join(elem...)); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("missing library", func(t *testing.T) {
		outDir := packedOutput(t)
		remove(t, outDir, libcoffinName, "libcoffin.a")
		calls := recordCalls(t, -1)
		err := buildZombied("", outDir, "")
		if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "libcoffin") || len(*calls) != 0 {
			t.Errorf("error = %v after %d commands", err, len(*calls))
		}
	})
	t.Run("missing container file", func(t *testing.T) {
		outDir := packedOutput(t)
		remove(t, outDir, containersName, "zombie-hub", bundles.ConfigName)
		calls := recordCalls(t, -1)
		err := buildZombied("", outDir, "")
		if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "zombie-hub") || len(*calls) != 0 {
			t.Errorf("error = %v after %d commands", err, len(*calls))
		}
	})
	t.Run("compiler fails", func(t *testing.T) {
		outDir := packedOutput(t)
		recordCalls(t, 0)
		if err := buildZombied("", outDir, ""); !errors.Is(err, errTest) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("old binary cannot be removed", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Fatal("this test must not run as root, because root ignores permissions")
		}
		outDir := packedOutput(t)
		calls := recordCalls(t, -1)
		binDir := filepath.Join(outDir, binName)
		writeFile(t, filepath.Join(binDir, "zombied"), []byte("old"))
		if err := os.Chmod(binDir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(binDir, 0o755) })
		if err := buildZombied("", outDir, ""); !errors.Is(err, os.ErrPermission) || len(*calls) != 0 {
			t.Errorf("error = %v after %d commands", err, len(*calls))
		}
	})
	t.Run("overlay cannot be written", func(t *testing.T) {
		outDir := packedOutput(t)
		writeFile(t, filepath.Join(outDir, overlayName, "x"), nil)
		if err := buildZombied("", outDir, ""); err == nil {
			t.Error("no error")
		}
	})
}

// TestCLI verifies the build of the CLI and its failure.
func TestCLI(t *testing.T) {
	calls := recordCalls(t, 1)
	if err := buildCLI("", "out", "arm64"); err != nil {
		t.Fatal(err)
	}
	if args := (*calls)[0].args; args[len(args)-1] != "./cmd/zombie" {
		t.Errorf("arguments = %v", args)
	}
	if err := buildCLI("", "out", "arm64"); !errors.Is(err, errTest) {
		t.Errorf("error = %v", err)
	}
}
