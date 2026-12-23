package lint

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCheckRestrictionsShell verifies shell script detection.
func TestCheckRestrictionsShell(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "run.sh"), []byte("#!/bin/bash\necho hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkRestrictions(dir, []string{"run.sh"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
	if failures[0].File != "run.sh" {
		t.Errorf("file = %q", failures[0].File)
	}
}

// TestCheckRestrictionsPython verifies Python file detection.
func TestCheckRestrictionsPython(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "script.py"), []byte("print('hi')"), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkRestrictions(dir, []string{"script.py"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckRestrictionsPerl verifies Perl file detection.
func TestCheckRestrictionsPerl(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "script.pl"), []byte("print 'hi'"), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkRestrictions(dir, []string{"script.pl"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckRestrictionsMakefile verifies Makefile detection.
func TestCheckRestrictionsMakefile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte("all:\n\techo hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkRestrictions(dir, []string{"Makefile"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckRestrictionsShebang verifies shebang line detection in non-extension files.
func TestCheckRestrictionsShebang(t *testing.T) {
	dir := t.TempDir()
	// A file with no restricted extension but a bash shebang.
	if err := os.WriteFile(filepath.Join(dir, "deploy"), []byte("#!/bin/bash\necho deploy"), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkRestrictions(dir, []string{"deploy"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
	if failures[0].Line != 1 {
		t.Errorf("Line = %d, want 1", failures[0].Line)
	}
}

// TestCheckRestrictionsPythonShebang verifies Python shebang detection.
func TestCheckRestrictionsPythonShebang(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tool"), []byte("#!/usr/bin/env python3\nimport sys"), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkRestrictions(dir, []string{"tool"})
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d", len(failures))
	}
}

// TestCheckRestrictionsCleanFile verifies that Go files pass restrictions.
func TestCheckRestrictionsCleanFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkRestrictions(dir, []string{"main.go"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestCheckRestrictionsBinarySkipsShebang verifies that binary files skip shebang checks.
func TestCheckRestrictionsBinarySkipsShebang(t *testing.T) {
	dir := t.TempDir()
	// Binary content starting with shebang-like bytes but containing NUL.
	if err := os.WriteFile(filepath.Join(dir, "binary"), append([]byte("#!/bin/bash\n"), 0x00), 0o600); err != nil {
		t.Fatal(err)
	}

	failures := checkRestrictions(dir, []string{"binary"})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures for binary file, got %d", len(failures))
	}
}

// TestCheckRestrictionsMultiple verifies multiple violations reported.
func TestCheckRestrictionsMultiple(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.sh", "b.py", "c.pl"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	failures := checkRestrictions(dir, []string{"a.sh", "b.py", "c.pl"})
	if len(failures) != 3 {
		t.Errorf("expected 3 failures, got %d", len(failures))
	}
}

// TestCheckRestrictionsAllExtensions verifies all restricted extensions.
func TestCheckRestrictionsAllExtensions(t *testing.T) {
	dir := t.TempDir()
	exts := []string{".sh", ".bash", ".zsh", ".py", ".pl", ".pm"}
	for _, ext := range exts {
		name := "file" + ext
		if err := os.WriteFile(filepath.Join(dir, name), []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
		failures := checkRestrictions(dir, []string{name})
		if len(failures) != 1 {
			t.Errorf("extension %s: expected 1 failure, got %d", ext, len(failures))
		}
	}
}
