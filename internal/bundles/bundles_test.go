package bundles

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/asymmetric-effort/zombie/internal/launcher"
)

// testFiles returns valid bundles for all services.
func testFiles(t *testing.T, version string) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	var manifest Manifest
	for _, service := range launcher.AllServices {
		name := string(service)
		binary := []byte(version + name)
		files[name+"/config.json"] = &fstest.MapFile{Data: []byte("config of " + name)}
		files[name+"/rootfs/"+name] = &fstest.MapFile{Data: binary}
		manifest.Services = append(manifest.Services, NewEntry(service, binary))
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	files[ManifestName] = &fstest.MapFile{Data: data}
	return files
}

// TestExtractWritesAllBundles verifies the extracted files and that a newer
// version replaces an older one completely.
func TestExtractWritesAllBundles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bundles")
	if err := extract(testFiles(t, "old "), dir); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(dir, "zombied", "rootfs", "leftover")
	if err := os.WriteFile(leftover, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extract(testFiles(t, "new "), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a file of the old bundle still exists")
	}
	for _, service := range launcher.AllServices {
		name := string(service)
		path := filepath.Join(dir, name, "rootfs", name)
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, []byte("new "+name)) {
			t.Errorf("binary of %s = %q, %v", name, data, err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm()&0o111 == 0 {
			t.Errorf("the binary of %s is not executable: %v", name, err)
		}
		config, err := os.ReadFile(filepath.Join(dir, name, "config.json"))
		if err != nil || string(config) != "config of "+name {
			t.Errorf("config of %s = %q, %v", name, config, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 7 {
		t.Errorf("the directory has %d entries, want 7: %v", len(entries), err)
	}
}

// TestExtractRefusesInvalidBundles verifies that damaged bundles are refused.
func TestExtractRefusesInvalidBundles(t *testing.T) {
	tests := map[string]func(files fstest.MapFS){
		"no manifest":      func(files fstest.MapFS) { delete(files, ManifestName) },
		"damaged manifest": func(files fstest.MapFS) { files[ManifestName].Data = []byte("{") },
		"missing service":  func(files fstest.MapFS) { files[ManifestName].Data = []byte("{}") },
		"no config":        func(files fstest.MapFS) { delete(files, "zombie-hub/config.json") },
		"no binary":        func(files fstest.MapFS) { delete(files, "zombie-hub/rootfs/zombie-hub") },
		"changed binary": func(files fstest.MapFS) {
			files["zombie-hub/rootfs/zombie-hub"].Data = []byte("changed")
		},
	}
	for name, damage := range tests {
		t.Run(name, func(t *testing.T) {
			files := testFiles(t, "")
			damage(files)
			dir := t.TempDir()
			if err := extract(files, dir); !errors.Is(err, ErrInvalid) {
				t.Errorf("extract() = %v, want ErrInvalid", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "zombie-hub")); !errors.Is(err, fs.ErrNotExist) {
				t.Error("the damaged bundle was extracted")
			}
		})
	}
}

// TestExtractCannotWrite verifies the errors for the target directory.
func TestExtractCannotWrite(t *testing.T) {
	files := testFiles(t, "")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extract(files, file); err == nil {
		t.Error("extract() to a file succeeded")
	}
	if os.Geteuid() == 0 {
		t.Fatal("this test must not run as root, because root ignores permissions")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := extract(files, dir); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("extract() to a read-only directory = %v", err)
	}
	dir = t.TempDir()
	locked := filepath.Join(dir, "zombie-edge", "locked")
	if err := os.MkdirAll(filepath.Join(locked, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if err := extract(files, dir); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("extract() over a locked bundle = %v", err)
	}
}

// TestExtractWithoutBundles verifies the error of a binary without bundles.
func TestExtractWithoutBundles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bundles")
	if err := Extract([]byte(dir)); !errors.Is(err, ErrNotEmbedded) {
		t.Errorf("Extract() = %v, want ErrNotEmbedded", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Error("Extract() created the directory")
	}
}
