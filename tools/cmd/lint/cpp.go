package lint

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// libcoffinDir is the directory of the C++ code.
const libcoffinDir = "libcoffin"

// Pinned versions of the C++ tools. Another version has other checks, so the
// result of lint would depend on the computer.
const (
	clangTidy          = "clang-tidy-21"
	clangQuery         = "clang-query-21"
	clangFormatVersion = "version 21."
	cppcheckVersion    = "Cppcheck 2.19"
)

// targetOS is the operating system of this build. Tests replace it.
var targetOS = runtime.GOOS

// checkCpp checks the C++ files with clang-format, clang-tidy and cppcheck, and
// checks their comments and the place of their definitions.
// The configuration files in the root directory select the checks.
func checkCpp(root string, files []string) []Failure {
	var sources []string
	for _, f := range files {
		if hasExtension(f, ".cpp", ".cc", ".cxx", ".h", ".hpp") {
			sources = append(sources, f)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	// Most of the code is compiled only on Linux. On another system the tools
	// would see almost empty files and report no problems.
	if targetOS != "linux" {
		return []Failure{fileFailure(sources[0], "cannot check C++ on "+targetOS+": run lint on Linux")}
	}
	if failures := requireTools(sources[0], "clang-format", clangTidy, clangQuery, "cppcheck", "cmake", "ninja"); failures != nil {
		return failures
	}
	// clang-tidy and clang-query have their version in their name.
	versions := append(requireVersion(root, sources[0], "clang-format", clangFormatVersion),
		requireVersion(root, sources[0], "cppcheck", cppcheckVersion)...)
	if versions != nil {
		return versions
	}

	failures := eachParallel(sources, func(f string) []Failure { return checkClangFormat(root, f) })
	build := filepath.Join(root, "build", "lint")
	units, problems := compileCommands(root, build)
	if problems != nil {
		return append(failures, problems...)
	}
	for _, f := range sources {
		if hasExtension(f, ".cpp", ".cc", ".cxx") && !slices.Contains(units, f) {
			failures = append(failures, fileFailure(f, "file is not part of the CMake build, so it is not checked"))
		}
	}
	failures = append(failures, eachParallel(units, func(f string) []Failure { return runClangTidy(root, build, f) })...)
	failures = append(failures, runCppcheck(root, units)...)
	failures = append(failures, checkDeclarations(root, build, sources, units)...)
	return uniqueFailures(failures)
}

// requireVersion returns a failure if a tool has another version than the
// pinned one. rel is a file that needs the tool.
func requireVersion(root, rel, tool, version string) []Failure {
	stdout, stderr, err := defaultCmdRunner(root, tool, "--version")
	if err != nil {
		return toolFailures(rel, tool, string(stderr), err)
	}
	if !strings.Contains(string(stdout), version) {
		return []Failure{fileFailure(rel, fmt.Sprintf("%s has the wrong version: %q, want %q",
			tool, strings.TrimSpace(string(stdout)), version))}
	}
	return nil
}

// eachParallel calls check for each file, with one call for each processor at
// a time. The failures are in the order of the files.
func eachParallel(files []string, check func(f string) []Failure) []Failure {
	results := make([][]Failure, len(files))
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	var group sync.WaitGroup
	for i, f := range files {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i] = check(f)
		})
	}
	group.Wait()
	return slices.Concat(results...)
}

// uniqueFailures removes repeated failures, because each file that includes a
// header reports the problems of the header again.
func uniqueFailures(failures []Failure) []Failure {
	seen := map[Failure]bool{}
	return slices.DeleteFunc(failures, func(f Failure) bool {
		repeated := seen[f]
		seen[f] = true
		return repeated
	})
}

// compileCommands configures the build of libcoffin and returns the project
// files that it compiles.
func compileCommands(root, build string) ([]string, []Failure) {
	const list = libcoffinDir + "/CMakeLists.txt"
	_, stderr, err := defaultCmdRunner(root, "cmake", "-S", libcoffinDir, "-B", build, "-G", "Ninja",
		"-DCMAKE_EXPORT_COMPILE_COMMANDS=ON")
	if err != nil {
		return nil, []Failure{fileFailure(list, "cmake: "+strings.TrimSpace(string(stderr))+": "+err.Error())}
	}
	data, err := os.ReadFile(filepath.Join(build, "compile_commands.json"))
	var commands []struct{ File string }
	if err := errors.Join(err, json.Unmarshal(data, &commands)); err != nil {
		return nil, []Failure{fileFailure(list, "cannot read the compile commands: "+err.Error())}
	}
	var units []string
	for _, command := range commands {
		if rel := relativeTo(root, command.File); strings.HasPrefix(rel, libcoffinDir+"/") {
			units = append(units, rel)
		}
	}
	return units, nil
}

// relativeTo returns a path relative to root, with slashes. A path outside
// root is unchanged.
func relativeTo(root, path string) string {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return path
	}
	rel, err := filepath.Rel(absolute, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return path
	}
	return filepath.ToSlash(rel)
}

// runClangTidy checks one file, and the headers of the project that it
// includes. It uses the .clang-tidy file of the repository.
func runClangTidy(root, build, rel string) []Failure {
	stdout, stderr, err := defaultCmdRunner(root, clangTidy, "-p", build, "--quiet", rel)
	return diagnostics(root, rel, "clang-tidy", stdout, stderr, err)
}

// runCppcheck checks all .cpp files together, so that it finds unused
// functions. It checks a header with the files that include it, because alone
// the members of its classes would seem unused.
func runCppcheck(root string, files []string) []Failure {
	args := []string{
		"--enable=all",
		"--inconclusive",
		"--check-level=exhaustive",
		"--error-exitcode=1",
		"--quiet",
		"--language=c++",
		"--std=c++23",
		"--library=googletest",
		"--suppressions-list=.cppcheck",
		"--template={file}:{line}:{column}: {severity}: {message} [{id}]",
		"--template-location=",
		"-I", libcoffinDir + "/include",
		"-I", libcoffinDir + "/test/include",
		"-D__linux__",
		"-D__aarch64__",
	}
	stdout, stderr, err := defaultCmdRunner(root, "cppcheck", append(args, files...)...)
	return diagnostics(root, files[0], "cppcheck", stdout, stderr, err)
}

// diagnostics converts the output of a C++ tool into failures. The source
// text that follows a diagnostic is not reported.
func diagnostics(root, rel, tool string, stdout, stderr []byte, err error) []Failure {
	var failures []Failure
	for line := range strings.Lines(string(stdout) + "\n" + string(stderr)) {
		match := toolLine.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil || strings.HasPrefix(match[3], "note: ") {
			continue
		}
		failure := toolFailures(rel, tool, line, nil)[0]
		failure.File = relativeTo(root, failure.File)
		failure.Message = strings.Replace(failure.Message, ",-warnings-as-errors]", "]", 1)
		failures = append(failures, failure)
	}
	if err != nil && failures == nil {
		output := strings.TrimSpace(string(stdout) + string(stderr))
		return []Failure{fileFailure(rel, tool+" failed: "+output+": "+err.Error())}
	}
	return failures
}

func init() {
	registerChecker("cpp", checkCpp)
}
