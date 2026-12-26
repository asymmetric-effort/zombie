package lint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cppProject makes a repository that has the C++ configuration of this one and
// a library with the given files in libcoffin.
func cppProject(t *testing.T, files map[string]string) (string, []string) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{".clang-format", ".clang-tidy", ".cppcheck"} {
		data, err := os.ReadFile("../../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		writeSample(t, root, name, string(data))
	}
	writeSample(t, root, "libcoffin/CMakeLists.txt", "cmake_minimum_required(VERSION 3.25)\nset(CMAKE_CXX_COMPILER clang++)\n"+
		"project(a LANGUAGES CXX)\nset(CMAKE_CXX_STANDARD 23)\nadd_library(a STATIC src/a.cpp)\ntarget_include_directories(a PUBLIC include)\n")
	var names []string
	for name, content := range files {
		writeSample(t, root, name, content)
		names = append(names, name)
	}
	return root, names
}

const (
	cppHeader = "#ifndef A_H\n#define A_H\n\nnamespace a {\n\nint twice(int value);\n\n}  // namespace a\n\n#endif\n"
	cppSource = "#include \"a.h\"\n\nnamespace a {\n\nint twice(int value) { return value + value; }\n\n}  // namespace a\n"
)

// TestCpp verifies the C++ checker with the real tools.
func TestCpp(t *testing.T) {
	tests := []struct {
		name   string
		header string
		source string
		want   []string
	}{
		{"format", cppHeader, strings.Replace(cppSource, "{ return", "{   return", 1), []string{"libcoffin/src/a.cpp:5: file not formatted by clang-format"}},
		{"clang-tidy", cppHeader, strings.Replace(cppSource, "return value + value;", "return value * 7;", 1), []string{"libcoffin/src/a.cpp:5: clang-tidy: ", "magic-numbers"}},
		{"problem in a header", strings.Replace(cppHeader, "int value", "int value = 1", 1), cppSource, []string{"libcoffin/include/a.h:6: clang-tidy: ", "fuchsia-default-arguments-declarations"}},
		{"cppcheck", cppHeader, cppSource, []string{"libcoffin/src/a.cpp:5: cppcheck: ", "[unusedFunction]"}},
		{"syntax error", cppHeader, strings.Replace(cppSource, "value + value;", "value +;", 1), []string{"libcoffin/src/a.cpp:5: clang-tidy: error: expected expression"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root, files := cppProject(t, map[string]string{"libcoffin/include/a.h": test.header, "libcoffin/src/a.cpp": test.source})
			failures := checkCpp(root, files)
			for _, failure := range failures {
				text, found := failure.String(), true
				for _, part := range test.want {
					found = found && strings.Contains(text, part)
				}
				if found {
					return
				}
			}
			t.Errorf("failures = %v, want one with %q", failures, test.want)
		})
	}

	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		// The second function uses the first one, and main uses the second one.
		root, files := cppProject(t, map[string]string{
			"libcoffin/include/a.h": cppHeader,
			"libcoffin/src/a.cpp": strings.Replace(strings.Replace(cppSource, "}  // namespace a\n",
				"}  // namespace a\n\nint main() { return a::twice(EXIT_SUCCESS); }\n", 1),
				"#include \"a.h\"\n", "#include \"a.h\"\n\n#include <cstdlib>\n", 1),
		})
		if failures := checkCpp(root, files); len(failures) != 0 {
			t.Errorf("failures = %v, want none", failures)
		}
	})
	t.Run("file outside the build", func(t *testing.T) {
		t.Parallel()
		root, _ := cppProject(t, map[string]string{"libcoffin/include/a.h": cppHeader, "libcoffin/src/a.cpp": cppSource, "libcoffin/src/b.cpp": ""})
		failures := checkCpp(root, []string{"libcoffin/src/b.cpp"})
		if len(failures) == 0 || !strings.Contains(failures[0].String(), "libcoffin/src/b.cpp:1: file is not part of the CMake build") {
			t.Errorf("failures = %v", failures)
		}
	})
	t.Run("invalid CMakeLists.txt", func(t *testing.T) {
		t.Parallel()
		root, files := cppProject(t, map[string]string{"libcoffin/src/a.cpp": cppSource})
		writeSample(t, root, "libcoffin/CMakeLists.txt", "bogus()\n")
		compareFailures(t, "libcoffin/CMakeLists.txt", checkCpp(root, files), []string{"1: cmake: "})
	})
	t.Run("no compile commands", func(t *testing.T) {
		t.Parallel()
		root, files := cppProject(t, map[string]string{"libcoffin/src/a.cpp": cppSource})
		if err := os.MkdirAll(filepath.Join(root, "build/lint/compile_commands.json"), 0o755); err != nil {
			t.Fatal(err)
		}
		compareFailures(t, "libcoffin/CMakeLists.txt", checkCpp(root, files), []string{"1: "})
	})
}
