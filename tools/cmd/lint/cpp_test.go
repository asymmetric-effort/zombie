package lint

import (
	"errors"
	"testing"
)

// TestCppNotOnLinux verifies that lint does not accept C++ that it cannot
// check on this system.
func TestCppNotOnLinux(t *testing.T) {
	original := targetOS
	t.Cleanup(func() { targetOS = original })
	targetOS = "darwin"
	compareFailures(t, "a.h", checkCpp(t.TempDir(), []string{"a.md", "a.h", "b.cpp"}), []string{"1: cannot check C++ on darwin"})
	compareFailures(t, "", checkCpp(t.TempDir(), []string{"a.md"}), nil)
}

// TestCppMissingTools verifies that each C++ tool is required.
func TestCppMissingTools(t *testing.T) {
	original, originalPath := targetOS, lookPath
	t.Cleanup(func() { targetOS, lookPath = original, originalPath })
	targetOS = "linux"
	for _, tool := range []string{"clang-format", clangTidy, clangQuery, "cppcheck", "cmake", "ninja"} {
		t.Run(tool, func(t *testing.T) {
			lookPath = func(name string) (string, error) {
				if name == tool {
					return "", errors.New(name + " is missing")
				}
				return name, nil
			}
			compareFailures(t, "a.cpp", checkCpp(t.TempDir(), []string{"a.cpp"}), []string{"1: " + tool + " is missing"})
		})
	}
}

// TestDiagnostics verifies how the output of a tool becomes failures.
func TestDiagnostics(t *testing.T) {
	root := t.TempDir()
	const output = "/usr/include/x.h:3:1: warning: outside [a]\n" +
		"b.cpp:7:2: error: bad code [b,-warnings-as-errors]\n   7 | code\nb.cpp:8:2: note: detail\n"
	got := diagnostics(root, "a.cpp", "tool", []byte(output), []byte(root+"/c.h:9:1: warning: inside [c]\n"), nil)
	want := []Failure{
		{File: "/usr/include/x.h", Line: 3, Message: "tool: warning: outside [a]"},
		{File: "b.cpp", Line: 7, Message: "tool: error: bad code [b]"},
		{File: "c.h", Line: 9, Message: "tool: warning: inside [c]"},
	}
	if len(got) != len(want) {
		t.Fatalf("failures = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("failure %d = %v, want %v", i, got[i], want[i])
		}
	}
	// A tool that fails without a diagnostic did not check the file.
	compareFailures(t, "a.cpp", diagnostics(root, "a.cpp", "tool", nil, []byte("no such option\n"), errors.New("exit status 1")),
		[]string{"1: tool failed: no such option: exit status 1"})
}

// TestRequireVersion verifies that a tool must have the pinned version.
func TestRequireVersion(t *testing.T) {
	root := t.TempDir()
	compareFailures(t, "", requireVersion(root, "a.cpp", "git", "git version "), nil)
	compareFailures(t, "a.cpp", requireVersion(root, "a.cpp", "git", "version zero"), []string{"1: git has the wrong version: "})
	compareFailures(t, "a.cpp", requireVersion(root, "a.cpp", "no-such-tool", ""), []string{"1: no-such-tool: "})
}

// TestFileComment verifies the check of the comment at the start of a file.
func TestFileComment(t *testing.T) {
	tests := []struct {
		name, content string
		want          []string
	}{
		{"valid", "/**\n * @file a.h\n * @copyright A\n */\n", nil},
		{"empty", "", []string{"1: the file does not start with a Doxygen comment"}},
		{"another comment", "/*\n * @file a.h\n * @copyright A\n */\n", []string{"1: the file does not start with a Doxygen comment"}},
		{"no end", "/**\n * @file a.h\n * @copyright A\n", []string{"1: the file does not start with a Doxygen comment"}},
		{"another name", "/**\n * @file b.h\n * @copyright A\n */\n", []string{"1: the file comment has no @file a.h"}},
		{"no tags", "/**\n * A.\n */\n", []string{"1: the file comment has no @file a.h", "1: the file comment has no @copyright"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeSample(t, root, "a.h", test.content)
			compareFailures(t, "a.h", checkFileComment(root, "a.h"), test.want)
		})
	}
	compareFailures(t, "a.h", checkFileComment(t.TempDir(), "a.h"), []string{"1: "})
}

// TestCommentsOfMissingFile verifies that a file that lint cannot read is a
// failure.
func TestCommentsOfMissingFile(t *testing.T) {
	declarations := map[place]*declaration{{file: "a.h", line: 1, column: 1}: {kind: "type"}}
	compareFailures(t, "a.h", checkComments(t.TempDir(), declarations), []string{"1: "})
}
