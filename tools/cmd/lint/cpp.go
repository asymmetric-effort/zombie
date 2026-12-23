package lint

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// checkCpp runs clang-tidy and cppcheck on C++ source files.
// It skips silently when no C++ files exist.  When tools are not
// installed it emits a warning on stderr and skips.
func checkCpp(root string, files []string) []Failure {
	var cppFiles []string
	for _, f := range files {
		if hasExtension(f, ".cpp", ".cc", ".cxx", ".h", ".hpp") {
			cppFiles = append(cppFiles, f)
		}
	}
	if len(cppFiles) == 0 {
		return nil
	}

	var failures []Failure

	// clang-tidy
	if _, err := exec.LookPath("clang-tidy"); err != nil {
		fmt.Fprintln(os.Stderr, "lint: warning: clang-tidy not found, skipping C++ tidy checks")
	} else {
		failures = append(failures, runClangTidy(root, cppFiles)...)
	}

	// cppcheck
	if _, err := exec.LookPath("cppcheck"); err != nil {
		fmt.Fprintln(os.Stderr, "lint: warning: cppcheck not found, skipping C++ static analysis")
	} else {
		failures = append(failures, runCppcheck(root, cppFiles)...)
	}

	return failures
}

// runClangTidy runs clang-tidy on each file and collects diagnostics.
func runClangTidy(root string, files []string) []Failure {
	var failures []Failure
	for _, f := range files {
		// Skip header files for clang-tidy (it needs compilation units).
		if hasExtension(f, ".h", ".hpp") {
			continue
		}
		args := []string{f, "--", "-std=c++23"}
		cmd := exec.Command("clang-tidy", args...)
		cmd.Dir = root
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			combined := string(out) + stderr.String()
			for _, line := range strings.Split(combined, "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "clang-tidy") {
					continue
				}
				failures = append(failures, Failure{
					File:    f,
					Message: fmt.Sprintf("clang-tidy: %s", line),
				})
			}
		}
	}
	return failures
}

// runCppcheck runs cppcheck on all C++ files.
func runCppcheck(root string, files []string) []Failure {
	args := append([]string{"--enable=all", "--error-exitcode=1", "--quiet"}, files...)
	cmd := exec.Command("cppcheck", args...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	_ = cmd.Run()
	var failures []Failure
	for _, line := range strings.Split(stderr.String(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		failures = append(failures, Failure{
			File:    ".",
			Message: fmt.Sprintf("cppcheck: %s", line),
		})
	}
	return failures
}

func init() {
	registerChecker("cpp", checkCpp)
}
