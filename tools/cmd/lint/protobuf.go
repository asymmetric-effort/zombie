package lint

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// protocLookPath checks whether protoc is available.
var protocLookPath LookPathFunc = exec.LookPath

// protocCmdRunner is the CmdRunner used by the protobuf checker.
var protocCmdRunner CmdRunner = defaultCmdRunner

// checkProtobuf validates .proto files.  When protoc is not installed it
// emits a warning and skips.
func checkProtobuf(root string, files []string) []Failure {
	var protoFiles []string
	for _, f := range files {
		if hasExtension(f, ".proto") {
			protoFiles = append(protoFiles, f)
		}
	}
	if len(protoFiles) == 0 {
		return nil
	}

	var failures []Failure

	// Basic syntax checks (always run).
	for _, f := range protoFiles {
		failures = append(failures, validateProtoFile(root, f)...)
	}

	// protoc validation (optional).
	if _, err := protocLookPath("protoc"); err != nil {
		fmt.Fprintln(os.Stderr, "lint: warning: protoc not found, skipping protobuf compilation check")
	} else {
		failures = append(failures, runProtoc(root, protoFiles)...)
	}

	return failures
}

// validateProtoFile performs basic validation on a .proto file.
func validateProtoFile(root, rel string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return []Failure{{File: rel, Message: "cannot read file: " + err.Error()}}
	}

	if !utf8.Valid(data) {
		return []Failure{{File: rel, Message: "file is not valid UTF-8"}}
	}

	var failures []Failure
	content := string(data)
	lines := strings.Split(content, "\n")

	hasSyntax := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "syntax") {
			hasSyntax = true
		}
		// Check for tabs in indentation.
		if len(line) > 0 && line[0] == '\t' {
			failures = append(failures, Failure{
				File:    rel,
				Line:    i + 1,
				Message: "tab indentation (use spaces)",
			})
		}
	}

	if !hasSyntax {
		failures = append(failures, Failure{
			File:    rel,
			Message: "missing syntax declaration",
		})
	}

	return failures
}

// runProtoc runs protoc to check .proto files for compilation errors.
func runProtoc(root string, files []string) []Failure {
	// Collect unique directories containing proto files for -I flags.
	dirs := make(map[string]bool)
	for _, f := range files {
		dirs[filepath.Dir(filepath.Join(root, f))] = true
	}
	var includes []string
	for d := range dirs {
		includes = append(includes, "-I", d)
	}

	var failures []Failure
	for _, f := range files {
		args := append([]string{}, includes...)
		args = append(args, "--descriptor_set_out=/dev/null", filepath.Join(root, f))
		stdout, stderr, err := protocCmdRunner("", "protoc", args...)
		if err != nil {
			combined := strings.TrimSpace(string(stdout) + string(stderr))
			for _, line := range strings.Split(combined, "\n") {
				line = strings.TrimSpace(line)
				if line != "" {
					failures = append(failures, Failure{
						File:    f,
						Message: "protoc: " + line,
					})
				}
			}
		}
	}
	return failures
}

func init() {
	registerChecker("protobuf", checkProtobuf)
}
