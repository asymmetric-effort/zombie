package build

import (
	"os"
	"path/filepath"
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
	dir := t.TempDir()
	coffinDir := filepath.Join(dir, "libcoffin")
	if err := os.MkdirAll(coffinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmakePath := filepath.Join(coffinDir, "CMakeLists.txt")
	if err := os.WriteFile(cmakePath, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Make it unreadable.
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
