package build

import (
	"os"
	"path/filepath"
	"testing"
)

// TestBuildContainersMkdirFails verifies error when MkdirAll fails during
// container layout creation.
func TestBuildContainersMkdirFails(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	binDir := filepath.Join(outDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create stub service binaries.
	for _, svc := range services {
		if err := os.WriteFile(filepath.Join(binDir, svc), []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Block the containers directory by placing a regular file where the
	// directory needs to be created.
	containerDir := filepath.Join(outDir, "containers")
	// Create a file that blocks MkdirAll for the first service.
	svcDir := filepath.Join(containerDir, services[0])
	if err := os.MkdirAll(filepath.Dir(svcDir), 0o755); err != nil {
		t.Fatal(err)
	}
	// Place a regular file at the service directory path so MkdirAll fails.
	if err := os.WriteFile(svcDir, []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := buildContainers("", outDir, "")
	if err == nil {
		t.Error("expected error when MkdirAll fails")
	}
}

// TestBuildContainersWriteFileFails verifies error when WriteFile fails during
// oci-layout creation.
func TestBuildContainersWriteFileFails(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	binDir := filepath.Join(outDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Create stub service binaries.
	for _, svc := range services {
		if err := os.WriteFile(filepath.Join(binDir, svc), []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Create the layout directory structure but make the oci-layout path a
	// directory so WriteFile fails.
	for _, sub := range []string{"blobs/sha256", "refs"} {
		d := filepath.Join(outDir, "containers", services[0], sub)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ociLayout := filepath.Join(outDir, "containers", services[0], "oci-layout")
	if err := os.MkdirAll(ociLayout, 0o755); err != nil {
		t.Fatal(err)
	}

	err := buildContainers("", outDir, "")
	if err == nil {
		t.Error("expected error when WriteFile fails (oci-layout is a directory)")
	}
}
