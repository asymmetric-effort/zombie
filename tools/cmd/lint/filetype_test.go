package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFileCategoryExtensions verifies extension-based classification.
func TestFileCategoryExtensions(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"src/main.go", "go"},
		{"go.mod", "go-mod"},
		{"go.sum", "go-sum"},
		{"proto/msg.proto", "protobuf"},
		{"README.md", "markdown"},
		{"config.json", "json"},
		{"config.yaml", "yaml"},
		{"config.yml", "yaml"},
		{"notes.txt", "plaintext"},
		{"src/lib.h", "cpp"},
		{"src/lib.hpp", "cpp"},
		{"src/lib.cpp", "cpp"},
		{"src/lib.cc", "cpp"},
		{"src/lib.cxx", "cpp"},
		{"build.cmake", "cmake"},
		{"sdk/tls/cacert.pem", "certificate"},
	}

	for _, tt := range tests {
		got := fileCategory(tt.path)
		if got != tt.want {
			t.Errorf("fileCategory(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

// TestFileCategoryBasenames verifies exact basename matching.
func TestFileCategoryBasenames(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"CMakeLists.txt", "cmake"},
		{"libcoffin/CMakeLists.txt", "cmake"},
		{"LICENSE", "license"},
		{".gitignore", "gitignore"},
		{"cmd/zombied/Dockerfile", "dockerfile"},
	}

	for _, tt := range tests {
		got := fileCategory(tt.path)
		if got != tt.want {
			t.Errorf("fileCategory(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

// TestFileCategoryDirectoryPrefixes verifies directory-based rules.
func TestFileCategoryDirectoryPrefixes(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{".github/workflows/ci.yaml", "workflow"},
		{".github/dependabot.yml", "github"},
	}

	for _, tt := range tests {
		got := fileCategory(tt.path)
		if got != tt.want {
			t.Errorf("fileCategory(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

// TestFileCategoryUnknown verifies unknown files return empty string.
func TestFileCategoryUnknown(t *testing.T) {
	got := fileCategory("mystery.xyz")
	if got != "" {
		t.Errorf("fileCategory(mystery.xyz) = %q, want empty", got)
	}
}

// TestCheckFiletypesAllKnown verifies no failures for known files.
func TestCheckFiletypesAllKnown(t *testing.T) {
	files := []string{"main.go", "config.yaml", "LICENSE", "README.md"}
	failures := checkFiletypes("/tmp", files)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestCheckFiletypesUnknown verifies failure for unknown file.
func TestCheckFiletypesUnknown(t *testing.T) {
	files := []string{"main.go", "data.xyz"}
	failures := checkFiletypes("/tmp", files)
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
	if failures[0].File != "data.xyz" {
		t.Errorf("failure file = %q", failures[0].File)
	}
}

// TestCheckCertificatesValid verifies valid PEM files pass.
func TestCheckCertificatesValid(t *testing.T) {
	dir := t.TempDir()
	pemData := `-----BEGIN CERTIFICATE-----
MIIBhTCCASugAwIBAgIQIRi6zePL6mKjOipn+dNuaTAKBggqhkjOPQQDAjAS
-----END CERTIFICATE-----
`
	if err := os.WriteFile(filepath.Join(dir, "cert.pem"), []byte(pemData), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkCertificates(dir, []string{"cert.pem"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failures)
	}
}

// TestCheckCertificatesInvalidPEM verifies invalid PEM file fails.
func TestCheckCertificatesInvalidPEM(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.pem"), []byte("not a pem file"), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkCertificates(dir, []string{"bad.pem"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckCertificatesNoPEM verifies no failures when no .pem files present.
func TestCheckCertificatesNoPEM(t *testing.T) {
	failures := checkCertificates("/tmp", []string{"main.go", "README.md"})
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestCheckCertificatesMissingFile verifies graceful handling of missing files.
func TestCheckCertificatesMissingFile(t *testing.T) {
	failures := checkCertificates("/nonexistent", []string{"missing.pem"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestValidatePEMNotUTF8 verifies that non-UTF-8 .pem files fail.
func TestValidatePEMNotUTF8(t *testing.T) {
	dir := t.TempDir()
	// Invalid UTF-8 bytes.
	if err := os.WriteFile(filepath.Join(dir, "bad.pem"), []byte{0xFF, 0xFE, 0x00, 0x01}, 0o600); err != nil {
		t.Fatal(err)
	}

	failures := validatePEM(dir, "bad.pem")
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
	if failures[0].Message != "file is not valid UTF-8" {
		t.Errorf("message = %q", failures[0].Message)
	}
}

// TestDirectoryPrefixOrder verifies that no directory comes after its parent,
// because the parent would then hide it.
func TestDirectoryPrefixOrder(t *testing.T) {
	for i, parent := range knownDirectoryPrefixes {
		for _, later := range knownDirectoryPrefixes[i+1:] {
			if strings.HasPrefix(later.prefix, parent.prefix) {
				t.Errorf("%s hides %s", parent.prefix, later.prefix)
			}
		}
	}
}
