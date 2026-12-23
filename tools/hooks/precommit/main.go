// Package main implements the pre-commit hook binary.  It runs gofmt on
// staged Go files and re-stages them, then runs go vet on changed Go
// packages.  It exits non-zero if any check fails, blocking the commit.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "pre-commit: %v\n", err)
		os.Exit(1)
	}
}

// run executes all pre-commit checks.
func run() error {
	files, err := stagedFiles()
	if err != nil {
		return fmt.Errorf("listing staged files: %w", err)
	}

	goFiles := filterGoFiles(files)

	if len(goFiles) > 0 {
		if err := runGofmt(goFiles); err != nil {
			return err
		}
		if err := runGoVet(goFiles); err != nil {
			return err
		}
	}

	return nil
}

// stagedFiles returns the list of files staged for commit.
func stagedFiles() ([]string, error) {
	cmd := exec.Command("git", "diff", "--cached", "--name-only")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	text := strings.TrimSpace(string(out))
	if text == "" {
		return nil, nil
	}

	return strings.Split(text, "\n"), nil
}

// filterGoFiles returns only the .go files from the list.
func filterGoFiles(files []string) []string {
	var result []string
	for _, f := range files {
		if strings.ToLower(filepath.Ext(f)) == ".go" {
			result = append(result, f)
		}
	}
	return result
}

// runGofmt formats each Go file with gofmt -w, then re-stages it.
func runGofmt(files []string) error {
	for _, f := range files {
		cmd := exec.Command("gofmt", "-w", f)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("gofmt %s: %w", f, err)
		}

		cmd = exec.Command("git", "add", f)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git add %s: %w", f, err)
		}
	}
	fmt.Fprintln(os.Stdout, "pre-commit: gofmt passed")
	return nil
}

// runGoVet runs go vet on packages containing the changed Go files.
func runGoVet(files []string) error {
	pkgs := make(map[string]bool)
	for _, f := range files {
		dir := filepath.Dir(f)
		if dir == "" || dir == "." {
			dir = "."
		}
		pkgs["./"+dir] = true
	}

	args := []string{"vet"}
	for pkg := range pkgs {
		args = append(args, pkg)
	}

	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go vet failed: %w", err)
	}

	fmt.Fprintln(os.Stdout, "pre-commit: go vet passed")
	return nil
}
