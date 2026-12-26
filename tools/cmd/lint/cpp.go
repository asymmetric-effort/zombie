package lint

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CmdRunner executes an external command and returns combined
// stdout, stderr, and any error.
type CmdRunner func(dir string, name string, args ...string) (stdout []byte, stderr []byte, err error)

// defaultCmdRunner is the production CmdRunner that delegates to exec.Command.
func defaultCmdRunner(dir string, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	out, err := cmd.Output()
	return out, stderrBuf.Bytes(), err
}

// LookPathFunc checks whether a program exists in PATH.
type LookPathFunc func(name string) (string, error)

// cppLookPath is the function used to check for C++ tools.
// Tests replace this to control behaviour.
var cppLookPath LookPathFunc = exec.LookPath

// cppCmdRunner is the CmdRunner used by the C++ checker.
// Tests replace this with a mock.
var cppCmdRunner CmdRunner = defaultCmdRunner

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
	if _, err := cppLookPath("clang-tidy"); err != nil {
		fmt.Fprintln(os.Stderr, "lint: warning: clang-tidy not found, skipping C++ tidy checks")
	} else {
		failures = append(failures, runClangTidy(root, cppFiles)...)
	}

	// cppcheck
	if _, err := cppLookPath("cppcheck"); err != nil {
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
		// Skip test files — they depend on GoogleTest which is fetched
		// by CMake at build time, not installed system-wide.
		if strings.Contains(f, "/test/") || strings.Contains(f, "test_") {
			continue
		}
		includeDir := filepath.Join(root, "libcoffin", "include")
		srcDir := filepath.Join(root, "libcoffin", "src")
		args := []string{f, "--", "-std=c++23", "-stdlib=libc++", "-I" + includeDir, "-I" + srcDir}
		out, stderr, err := cppCmdRunner(root, "clang-tidy", args...)
		if err != nil {
			combined := string(out) + string(stderr)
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
	includeDir := filepath.Join(root, "libcoffin", "include")
	args := append([]string{
		"--enable=all",
		"--error-exitcode=1",
		"--quiet",
		"--language=c++",
		"--std=c++23",
		"--suppress=missingIncludeSystem",
		"--suppress=unusedStructMember",
		"--suppress=unknownMacro",
		"--suppress=checkersReport",
		"--suppress=variableScope",
		"--suppress=normalCheckLevelMaxBranches",
		"--suppress=unmatchedSuppression",
		"-I", includeDir,
	}, files...)
	_, stderr, _ := cppCmdRunner(root, "cppcheck", args...)
	var failures []Failure
	for _, line := range strings.Split(string(stderr), "\n") {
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
