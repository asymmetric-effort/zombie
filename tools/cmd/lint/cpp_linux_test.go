package lint

import (
	"os"
	"path/filepath"
	"slices"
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
	cppComment = "/// @name twice\n/// @brief Double a value.\n/// @param value The value.\n/// @return The result.\n"
	cppHeader  = "/**\n * @file a.h\n * @copyright A\n */\n\n#ifndef A_H\n#define A_H\n\nnamespace a {\n\n" + cppComment +
		"int twice(int value);\n\n}  // namespace a\n\n#endif\n"
	cppSource = "/**\n * @file a.cpp\n * @copyright A\n */\n\n#include \"a.h\"\n\nnamespace a {\n\n" + cppComment +
		"int twice(int value) { return value + value; }\n\n}  // namespace a\n"
)

// TestCpp verifies the C++ checker with the real tools.
func TestCpp(t *testing.T) {
	tests := []struct {
		name   string
		header string
		source string
		want   []string
	}{
		{"format", cppHeader, strings.Replace(cppSource, "{ return", "{   return", 1), []string{"libcoffin/src/a.cpp:14: file not formatted by clang-format"}},
		{"clang-tidy", cppHeader, strings.Replace(cppSource, "return value + value;", "return value * 7;", 1), []string{"libcoffin/src/a.cpp:14: clang-tidy: ", "magic-numbers"}},
		{"problem in a header", strings.Replace(cppHeader, "int value", "int value = 1", 1), cppSource, []string{"libcoffin/include/a.h:15: clang-tidy: ", "fuchsia-default-arguments-declarations"}},
		{"cppcheck", cppHeader, cppSource, []string{"libcoffin/src/a.cpp:14: cppcheck: ", "[unusedFunction]"}},
		{"syntax error", cppHeader, strings.Replace(cppSource, "value + value;", "value +;", 1), []string{"libcoffin/src/a.cpp:14: clang-tidy: error: expected expression"}},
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
				"}  // namespace a\n\n/// @name main\n/// @brief Run.\n/// @return The exit code.\nint main() { return a::twice(EXIT_SUCCESS); }\n", 1),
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

// declarationHeader and declarationSource have each type of declaration that
// needs a comment. A line that must be reported ends with "// want: " and the
// messages, separated by "; ".
const declarationHeader = `/**
 * @file a.h
 * @copyright A
 */

#ifndef A_H
#define A_H

/// @name Good
/// @brief A type.
class Good {
public:
    /// @name Good
    /// @brief A constructor.
    Good();
    /// @name Good
    /// @brief Not copyable.
    Good(const Good&) = delete;
    /**
     * @name get
     * @brief Return a value.
     * @tparam T A type.
     * @param first A parameter.
     * @param[in] second Another parameter.
     * @return The value.
     */
    template <typename T>
    T get(T first, const T& second) {
        return first + second;
    }
    /// @name size
    /// @brief Return a constant.
    /// @return The constant.
    static constexpr int size() { return 1; }
    /// @name fail
    /// @brief Throw.
    /// @param code A code.
    void fail(int code);  // want: the comment has no @throws, but the function throws an exception
    /// @name value
    /// @brief A property.
    int value = 0;
};

struct NoComment {  // want: type has no Doxygen comment
    NoComment() = default;  // want: definition in a header: move it to the .cpp file; function has no Doxygen comment
    NoComment(const NoComment&) = delete;  // want: function has no Doxygen comment
    int value;  // want: property has no Doxygen comment
    static int shared;  // want: property has no Doxygen comment
};

/// @brief An alias.
using Alias = int;  // want: the comment has no @name

/// @name Wrong
/// @brief An enumeration.
enum class Color { Red };  // want: @name Wrong is not the name of the type

/// @name Plain
/// @brief An enumeration.
enum Plain { First };  // want: use enum class: only the C interface needs a plain enum

/* @name inlined @brief An ordinary comment. */
inline void inlined() {}  // want: definition in a header: move it to the .cpp file; function has no Doxygen comment

/// @name counter
/// @brief A variable.
inline int counter = 0;  // want: definition in a header: move it to the .cpp file

/// @name compute
/// @param first A parameter.
/// @param other Not a parameter.
int compute(int first, int second);  // want: @param other is not a parameter; the comment has no @brief; the comment has no @param second; the comment has no @return

/// @name reset
/// @brief Do something.
/// @return Nothing.
void reset();  // want: the comment has @return, but nothing is returned

/// @name many
/// @brief A function with too many parameters.
/// @param p1 A. @param p2 A. @param p3 A. @param p4 A. @param p5 A. @param p6 A. @param p7 A. @param p8 A. @param p9 A.
void many(int p1, int p2, int p3, int p4, int p5, int p6, int p7, int p8, int p9);  // want: the function has more than 8 parameters

#endif
`

const declarationSource = `/**
 * @file a.cpp
 * @copyright A
 */

#include "a.h"

#define TEST(suite, name)      \
    class suite##_##name {     \
        void TestBody();       \
    };                         \
    void suite##_##name::TestBody()

/// @name Good
/// @brief A constructor.
Good::Good() = default;

/// @name fail
/// @brief Throw.
/// @param code A code.
/// @throws int always.
void Good::fail(int code) { throw code; }

/// @name throwAgain
/// @brief Throw.
static void throwAgain() { throw 1; }  // want: the comment has no @throws, but the function throws an exception

/// @name unit_Good
/// @brief A test.
TEST(Suite, unit_Good) { throwAgain(); }

TEST(Suite, unit_NoComment) {}  // want: test has no Doxygen comment
`

// TestDeclarations verifies that the check finds each type of declaration, and
// reports exactly the wrong ones.
func TestDeclarations(t *testing.T) {
	files := map[string]string{"libcoffin/include/a.h": declarationHeader, "libcoffin/src/a.cpp": declarationSource}
	root, sources := cppProject(t, files)
	var want []string
	for _, name := range []string{"libcoffin/include/a.h", "libcoffin/src/a.cpp"} {
		for i, line := range strings.Split(files[name], "\n") {
			if _, messages, found := strings.Cut(line, "// want: "); found {
				for message := range strings.SplitSeq(messages, "; ") {
					want = append(want, Failure{File: name, Line: i + 1, Message: message}.String())
				}
			}
		}
	}
	build := filepath.Join(root, "build/lint")
	units, failures := compileCommands(root, build)
	if failures != nil {
		t.Fatal(failures)
	}
	var got []string
	for _, failure := range checkDeclarations(root, build, sources, units) {
		got = append(got, failure.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("failures =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestDeclarationsNotChecked verifies that lint fails if clang-query cannot
// read a file or its queries.
func TestDeclarationsNotChecked(t *testing.T) {
	root, sources := cppProject(t, map[string]string{"libcoffin/src/a.cpp": "/**\n * @file a.cpp\n * @copyright A\n */\nint a() { return }\n"})
	build := filepath.Join(root, "build/lint")
	units, failures := compileCommands(root, build)
	if failures != nil {
		t.Fatal(failures)
	}
	if failures := checkDeclarations(root, build, sources, units); len(failures) == 0 {
		t.Error("a file with a syntax error has no failure")
	}
	if failures := checkDeclarations(root, filepath.Join(root, "missing"), sources, units); len(failures) != 1 {
		t.Errorf("failures = %v, want one", failures)
	}
}
