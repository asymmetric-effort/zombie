package build

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStepsOrdering verifies that steps are defined and have the expected names.
func TestStepsOrdering(t *testing.T) {
	expectedNames := []string{"libcoffin", "services", "containers", "zombied", "cli"}
	if len(steps) != len(expectedNames) {
		t.Fatalf("got %d steps, want %d", len(steps), len(expectedNames))
	}
	for i, s := range steps {
		if s.name != expectedNames[i] {
			t.Errorf("steps[%d].name = %q, want %q", i, s.name, expectedNames[i])
		}
		if s.fn == nil {
			t.Errorf("steps[%d].fn is nil", i)
		}
	}
}

// TestHasRealTargets verifies detection of CMake build targets.
func TestHasRealTargets(t *testing.T) {
	tests := []struct {
		content string
		want    bool
	}{
		{"cmake_minimum_required(VERSION 3.20)\nadd_library(mylib src.cpp)", true},
		{"add_executable(myapp main.cpp)", true},
		{"ADD_LIBRARY(mylib src.cpp)", true},
		{"ADD_EXECUTABLE(myapp main.cpp)", true},
		{"cmake_minimum_required(VERSION 3.20)\nproject(test)", false},
		{"", false},
		{"something_else add_library", true}, // hasRealTargets scans for substring
	}

	for _, tt := range tests {
		got := hasRealTargets([]byte(tt.content))
		if got != tt.want {
			t.Errorf("hasRealTargets(%q) = %v, want %v", tt.content, got, tt.want)
		}
	}
}

// TestMatchPrefix verifies byte prefix matching.
func TestMatchPrefix(t *testing.T) {
	if !matchPrefix([]byte("add_library(x)"), []byte("add_library")) {
		t.Error("expected match")
	}
	if matchPrefix([]byte("add"), []byte("add_library")) {
		t.Error("expected no match (data shorter than prefix)")
	}
	if matchPrefix([]byte("xyz_library"), []byte("add_library")) {
		t.Error("expected no match (different prefix)")
	}
	if !matchPrefix([]byte("hello"), []byte("hello")) {
		t.Error("expected exact match")
	}
	if matchPrefix(nil, []byte("x")) {
		t.Error("expected no match for nil data")
	}
}

// TestBuildLibcoffinSkipsMissingCMakeLists verifies graceful skip.
func TestBuildLibcoffinSkipsMissingCMakeLists(t *testing.T) {
	dir := t.TempDir()
	// No libcoffin/CMakeLists.txt exists.
	outDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := buildLibcoffin(dir, outDir, "amd64")
	if err != nil {
		t.Errorf("expected nil error, got: %v", err)
	}
}

// TestBuildLibcoffinSkipsNoTargets verifies skip when CMakeLists.txt has no real targets.
func TestBuildLibcoffinSkipsNoTargets(t *testing.T) {
	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coffinDir, "CMakeLists.txt"),
		[]byte("cmake_minimum_required(VERSION 3.20)\nproject(test)"), 0o600); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "build")
	err := buildLibcoffin(dir, outDir, "amd64")
	if err != nil {
		t.Errorf("expected nil error, got: %v", err)
	}
}

// TestServicesListNotEmpty verifies the services list is populated.
func TestServicesListNotEmpty(t *testing.T) {
	if len(services) == 0 {
		t.Error("services list is empty")
	}
	for _, svc := range services {
		if svc == "" {
			t.Error("empty service name")
		}
	}
}

// TestBuildContainersMissingBinary verifies error when binary is missing.
func TestBuildContainersMissingBinary(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	binDir := filepath.Join(outDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// No service binaries exist.

	err := buildContainers("", outDir, "")
	if err == nil {
		t.Error("expected error for missing binary")
	}
}

// TestBuildContainersSuccess verifies container layout creation.
func TestBuildContainersSuccess(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	binDir := filepath.Join(outDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create all service binaries.
	for _, svc := range services {
		if err := os.WriteFile(filepath.Join(binDir, svc), []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	err := buildContainers("", outDir, "")
	if err != nil {
		t.Fatalf("expected nil, got: %v", err)
	}

	// Verify OCI layout files.
	for _, svc := range services {
		layoutFile := filepath.Join(outDir, "containers", svc, "oci-layout")
		data, err := os.ReadFile(layoutFile)
		if err != nil {
			t.Errorf("missing oci-layout for %s: %v", svc, err)
			continue
		}
		if string(data) != `{"imageLayoutVersion":"1.0.0"}` {
			t.Errorf("oci-layout content for %s: %q", svc, data)
		}
	}
}

// TestRunCreatesBuildDir verifies Run creates the build directory.
func TestRunCreatesBuildDir(t *testing.T) {
	dir := t.TempDir()
	// Run will fail because there's nothing to build, but it should create build dir.
	_ = Run(dir)

	if _, err := os.Stat(filepath.Join(dir, "build")); err != nil {
		t.Errorf("build directory not created: %v", err)
	}
}

// TestBuildServicesNoGoMod verifies build fails without go.mod.
func TestBuildServicesNoGoMod(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(filepath.Join(outDir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := buildServices(dir, outDir, "amd64")
	if err == nil {
		t.Error("expected error when building without go.mod")
	}
}

// TestBuildZombiedNoGoMod verifies build fails without go.mod.
func TestBuildZombiedNoGoMod(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(filepath.Join(outDir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := buildZombied(dir, outDir, "amd64")
	if err == nil {
		t.Error("expected error when building without go.mod")
	}
}

// TestBuildCLINoGoMod verifies build fails without go.mod.
func TestBuildCLINoGoMod(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	if err := os.MkdirAll(filepath.Join(outDir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := buildCLI(dir, outDir, "amd64")
	if err == nil {
		t.Error("expected error when building without go.mod")
	}
}

// TestBuildLibcoffinReadError verifies error handling for unreadable CMakeLists.txt.
func TestBuildLibcoffinReadError(t *testing.T) {
	origLook := buildLookPath
	defer func() { buildLookPath = origLook }()
	buildLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }

	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmakePath := filepath.Join(coffinDir, "CMakeLists.txt")
	if err := os.WriteFile(cmakePath, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cmakePath, 0o000); err != nil {
		t.Skip("cannot change permissions")
	}
	defer os.Chmod(cmakePath, 0o600)

	outDir := filepath.Join(dir, "build")
	err := buildLibcoffin(dir, outDir, "amd64")
	if err == nil {
		t.Error("expected error for unreadable CMakeLists.txt")
	}
}

// --- Mock-based tests ---

// TestBuildServicesMocked verifies buildServices with mock runner.
func TestBuildServicesMocked(t *testing.T) {
	orig := buildCmdRunner
	defer func() { buildCmdRunner = orig }()
	var calls int
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error { calls++; return nil }
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	err := buildServices(dir, outDir, "amd64")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != len(services) {
		t.Errorf("expected %d calls, got %d", len(services), calls)
	}
}

// TestBuildServicesMockedError verifies buildServices error handling.
func TestBuildServicesMockedError(t *testing.T) {
	orig := buildCmdRunner
	defer func() { buildCmdRunner = orig }()
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error { return fmt.Errorf("fail") }
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	err := buildServices(dir, outDir, "amd64")
	if err == nil {
		t.Error("expected error")
	}
}

// TestBuildServicesMkdirError verifies mkdir failure.
func TestBuildServicesMkdirError(t *testing.T) {
	err := buildServices("/tmp", "/dev/null/impossible", "amd64")
	if err == nil {
		t.Error("expected error")
	}
}

// TestBuildZombiedMocked verifies buildZombied with mock runner.
func TestBuildZombiedMocked(t *testing.T) {
	orig := buildCmdRunner
	defer func() { buildCmdRunner = orig }()
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error { return nil }
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	err := buildZombied(dir, outDir, "amd64")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestBuildZombiedMockedError verifies buildZombied error.
func TestBuildZombiedMockedError(t *testing.T) {
	orig := buildCmdRunner
	defer func() { buildCmdRunner = orig }()
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error { return fmt.Errorf("fail") }
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	err := buildZombied(dir, outDir, "amd64")
	if err == nil {
		t.Error("expected error")
	}
}

// TestBuildZombiedMkdirError verifies mkdir failure.
func TestBuildZombiedMkdirError(t *testing.T) {
	err := buildZombied("/tmp", "/dev/null/impossible", "amd64")
	if err == nil {
		t.Error("expected error")
	}
}

// TestBuildCLIMocked verifies buildCLI with mock runner.
func TestBuildCLIMocked(t *testing.T) {
	orig := buildCmdRunner
	defer func() { buildCmdRunner = orig }()
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error { return nil }
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	err := buildCLI(dir, outDir, "amd64")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestBuildCLIMockedError verifies buildCLI error.
func TestBuildCLIMockedError(t *testing.T) {
	orig := buildCmdRunner
	defer func() { buildCmdRunner = orig }()
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error { return fmt.Errorf("fail") }
	dir := t.TempDir()
	outDir := filepath.Join(dir, "build")
	err := buildCLI(dir, outDir, "amd64")
	if err == nil {
		t.Error("expected error")
	}
}

// TestBuildCLIMkdirError verifies mkdir failure.
func TestBuildCLIMkdirError(t *testing.T) {
	err := buildCLI("/tmp", "/dev/null/impossible", "amd64")
	if err == nil {
		t.Error("expected error")
	}
}

// TestBuildLibcoffinWithRealTargets verifies the full cmake+ninja build path.
func TestBuildLibcoffinWithRealTargets(t *testing.T) {
	origRunner := buildCmdRunner
	origLook := buildLookPath
	defer func() { buildCmdRunner = origRunner; buildLookPath = origLook }()
	buildLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	var calls []string
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error {
		calls = append(calls, name)
		return nil
	}
	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coffinDir, "CMakeLists.txt"), []byte("add_library(coffin src.cpp)"), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "build")
	err := buildLibcoffin(dir, outDir, "amd64")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(calls) != 2 || calls[0] != "cmake" || calls[1] != "ninja" {
		t.Errorf("unexpected calls: %v", calls)
	}
}

// TestBuildLibcoffinCmakeFails verifies cmake failure handling.
func TestBuildLibcoffinCmakeFails(t *testing.T) {
	origRunner := buildCmdRunner
	origLook := buildLookPath
	defer func() { buildCmdRunner = origRunner; buildLookPath = origLook }()
	buildLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error {
		if name == "cmake" {
			return fmt.Errorf("cmake failed")
		}
		return nil
	}
	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coffinDir, "CMakeLists.txt"), []byte("add_library(coffin src.cpp)"), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "build")
	err := buildLibcoffin(dir, outDir, "amd64")
	if err == nil || !strings.Contains(err.Error(), "cmake configure") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestBuildLibcoffinNinjaFails verifies ninja failure.
func TestBuildLibcoffinNinjaFails(t *testing.T) {
	origRunner := buildCmdRunner
	origLook := buildLookPath
	defer func() { buildCmdRunner = origRunner; buildLookPath = origLook }()
	buildLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	buildCmdRunner = func(dir string, env []string, name string, args ...string) error {
		if name == "ninja" {
			return fmt.Errorf("ninja failed")
		}
		return nil
	}
	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coffinDir, "CMakeLists.txt"), []byte("add_library(coffin src.cpp)"), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "build")
	err := buildLibcoffin(dir, outDir, "amd64")
	if err == nil || !strings.Contains(err.Error(), "ninja build") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestBuildLibcoffinMissingTool verifies skip when tool not found.
func TestBuildLibcoffinMissingTool(t *testing.T) {
	origLook := buildLookPath
	defer func() { buildLookPath = origLook }()
	buildLookPath = func(name string) (string, error) {
		if name == "ninja" {
			return "", fmt.Errorf("not found")
		}
		return "/usr/bin/" + name, nil
	}
	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coffinDir, "CMakeLists.txt"), []byte("add_library(coffin src.cpp)"), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "build")
	err := buildLibcoffin(dir, outDir, "amd64")
	if err != nil {
		t.Errorf("expected nil (skip), got: %v", err)
	}
}

// TestBuildLibcoffinBuildDirError verifies error when build dir can't be created.
func TestBuildLibcoffinBuildDirError(t *testing.T) {
	origLook := buildLookPath
	defer func() { buildLookPath = origLook }()
	buildLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coffinDir, "CMakeLists.txt"), []byte("add_library(coffin src.cpp)"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := buildLibcoffin(dir, "/dev/null/impossible", "amd64")
	if err == nil || !strings.Contains(err.Error(), "creating libcoffin build directory") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunStepFailure verifies Run stops on first step failure.
func TestRunStepFailure(t *testing.T) {
	origSteps := steps
	defer func() { steps = origSteps }()
	callCount := 0
	steps = []step{
		{"s1", func(root, outDir, goarch string) error { callCount++; return fmt.Errorf("fail") }},
		{"s2", func(root, outDir, goarch string) error { callCount++; return nil }},
	}
	dir := t.TempDir()
	err := Run(dir)
	if err == nil {
		t.Error("expected error")
	}
	if callCount != 1 {
		t.Errorf("expected 1 call, got %d", callCount)
	}
}

// TestRunAllStepsSucceed verifies Run completes all steps.
func TestRunAllStepsSucceed(t *testing.T) {
	origSteps := steps
	defer func() { steps = origSteps }()
	callCount := 0
	steps = []step{
		{"s1", func(root, outDir, goarch string) error { callCount++; return nil }},
		{"s2", func(root, outDir, goarch string) error { callCount++; return nil }},
	}
	dir := t.TempDir()
	err := Run(dir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if callCount != 2 {
		t.Errorf("expected 2 calls, got %d", callCount)
	}
}

// TestRunMkdirError verifies Run handles build dir creation failure.
func TestRunMkdirError(t *testing.T) {
	err := Run("/dev/null/impossible")
	if err == nil || !strings.Contains(err.Error(), "creating build directory") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestDefaultBuildCmdRunnerError verifies the default runner.
func TestDefaultBuildCmdRunnerError(t *testing.T) {
	err := defaultBuildCmdRunner("", nil, "nonexistent-command-xyz")
	if err == nil {
		t.Error("expected error")
	}
}

// TestDefaultBuildCmdRunnerSuccess verifies the default runner.
func TestDefaultBuildCmdRunnerSuccess(t *testing.T) {
	err := defaultBuildCmdRunner("", nil, "true")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestBuildLibcoffinSkipsNoTargetsMocked verifies skip when no real targets.
func TestBuildLibcoffinSkipsNoTargetsMocked(t *testing.T) {
	origLook := buildLookPath
	defer func() { buildLookPath = origLook }()
	buildLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coffinDir, "CMakeLists.txt"), []byte("cmake_minimum_required(VERSION 3.20)\nproject(test)"), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "build")
	err := buildLibcoffin(dir, outDir, "amd64")
	if err != nil {
		t.Errorf("expected nil, got: %v", err)
	}
}
