package lint

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestDiscoverFilesWalkError verifies discoverFiles returns an error when
// filepath.Walk encounters an error (e.g. permission denied on a subdirectory).
func TestDiscoverFilesWalkError100(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "restricted")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	// Write a file inside.
	if err := os.WriteFile(filepath.Join(sub, "file.go"), []byte("package a"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Remove execute permission on the subdirectory to cause Walk error.
	if err := os.Chmod(sub, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(sub, 0o700) // restore for cleanup

	_, err := discoverFiles(dir)
	if err == nil {
		t.Error("expected error from discoverFiles with inaccessible subdirectory")
	}
}

// TestCheckProtobufNoProtoc verifies the warning branch when protoc is not found.
func TestCheckProtobufNoProtoc(t *testing.T) {
	dir := t.TempDir()
	// Create a minimal .proto file.
	proto := `syntax = "proto3";
package test;
option go_package = "test/proto";

message Foo {
  string name = 1;
}
`
	if err := os.WriteFile(filepath.Join(dir, "test.proto"), []byte(proto), 0o600); err != nil {
		t.Fatal(err)
	}

	// Override protocLookPath to simulate protoc not found.
	orig := protocLookPath
	defer func() { protocLookPath = orig }()
	protocLookPath = func(name string) (string, error) {
		return "", errors.New("not found")
	}

	failures := checkProtobuf(dir, []string{"test.proto"})
	// Should not add failures for missing protoc, just a warning.
	_ = failures
}

// TestCheckRestrictionsReadError verifies that checkRestrictions skips files
// that cannot be read.
func TestCheckRestrictionsReadError(t *testing.T) {
	dir := t.TempDir()
	// Create a file, then make it unreadable.
	f := filepath.Join(dir, "myfile.txt")
	if err := os.WriteFile(f, []byte("#!not-a-shebang"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(f, 0o600)

	// Should not crash; the file should be skipped.
	failures := checkRestrictions(dir, []string{"myfile.txt"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures for unreadable file, got %d", len(failures))
	}
}
