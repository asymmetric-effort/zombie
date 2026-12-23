package lint

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// checkGo runs gofmt -l and go vet on the repository.
func checkGo(root string, files []string) []Failure {
	var goFiles bool
	for _, f := range files {
		if hasExtension(f, ".go") {
			goFiles = true
			break
		}
	}
	if !goFiles {
		return nil
	}

	var failures []Failure

	// gofmt -l: list files that are not formatted.
	failures = append(failures, runGofmt(root)...)

	// go vet ./...
	failures = append(failures, runGoVet(root)...)

	return failures
}

// runGofmt runs gofmt -l on root and returns a failure per unformatted file.
func runGofmt(root string) []Failure {
	cmd := exec.Command("gofmt", "-l", ".")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return []Failure{{
			File:    ".",
			Message: fmt.Sprintf("gofmt failed: %v", err),
		}}
	}
	var failures []Failure
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		failures = append(failures, Failure{
			File:    line,
			Message: "file not formatted by gofmt",
		})
	}
	return failures
}

// runGoVet runs go vet ./... and returns a failure per diagnostic.
func runGoVet(root string) []Failure {
	cmd := exec.Command("go", "vet", "./...")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	var failures []Failure
	for _, line := range strings.Split(stderr.String(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// go vet output is typically "file.go:line:col: message"
		failures = append(failures, parseGoToolLine("go vet", line))
	}
	return failures
}

// parseGoToolLine parses a "file:line: msg" line from Go tool output.
func parseGoToolLine(tool, line string) Failure {
	// Try to parse "file:line:col: message" or "file:line: message".
	parts := strings.SplitN(line, ":", 4)
	if len(parts) >= 3 {
		file := parts[0]
		lineNo := 0
		fmt.Sscanf(parts[1], "%d", &lineNo)
		msg := strings.TrimSpace(strings.Join(parts[2:], ":"))
		if lineNo > 0 {
			return Failure{File: file, Line: lineNo, Message: fmt.Sprintf("%s: %s", tool, msg)}
		}
	}
	return Failure{File: ".", Message: fmt.Sprintf("%s: %s", tool, line)}
}

func init() {
	registerChecker("go", checkGo)
}
