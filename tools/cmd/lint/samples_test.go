package lint

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sample is a file and the failures that a checker must report for it. Each
// failure has the form "line: part of the message".
type sample struct {
	name    string
	content string
	want    []string
}

// writeSample writes a file in root.
func writeSample(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checkSamples writes each sample to the file rel, and compares the failures.
func checkSamples(t *testing.T, checker Checker, rel string, samples []sample) {
	t.Helper()
	samples = append(samples, sample{"not UTF-8", "a\xff\n", []string{"1: not valid UTF-8"}})
	for _, s := range samples {
		t.Run(s.name, func(t *testing.T) {
			root := t.TempDir()
			writeSample(t, root, rel, s.content)
			compareFailures(t, rel, checker(root, []string{rel, "other.go"}), s.want)
		})
	}
	t.Run("missing file", func(t *testing.T) {
		compareFailures(t, rel, checker(t.TempDir(), []string{rel}), []string{"1: cannot read file"})
	})
	t.Run("no such files", func(t *testing.T) {
		compareFailures(t, "", checker(t.TempDir(), []string{"other.go"}), nil)
	})
}

// compareFailures verifies the file, line and message of each failure.
func compareFailures(t *testing.T, rel string, got []Failure, want []string) {
	t.Helper()
	matches := slices.EqualFunc(got, want, func(f Failure, w string) bool {
		line, message, _ := strings.Cut(w, ": ")
		return f.File == rel && fmt.Sprint(f.Line) == line && strings.Contains(f.Message, message)
	})
	if !matches {
		t.Errorf("failures = %v, want %q", got, want)
	}
}

// TestJSON verifies the JSON checker.
func TestJSON(t *testing.T) {
	checkSamples(t, checkJSON, "a.json", []sample{
		{"valid", "{\n  \"a\": [\n    1\n  ]\n}\n", nil},
		{"wrong byte", "{\n  \"a\": x\n}\n", []string{"2: invalid JSON"}},
		{"wrong byte after blank lines", "\n\n{\n  \"a\": x\n}\n", []string{"4: invalid JSON"}},
		{"no end", "{\n  \"a\": 1\n", []string{"2: invalid JSON"}},
		{"empty", "", []string{"1: invalid JSON"}},
		{"wrong indentation", "{\n  \"a\": 1,\n    \"b\": 2\n}\n", []string{"3: wrong JSON format"}},
		{"no newline at the end", "{\n  \"a\": 1\n}", []string{"3: wrong JSON format"}},
	})
}

// TestYAML verifies the YAML checker.
func TestYAML(t *testing.T) {
	checkSamples(t, checkYAML, "a.yaml", []sample{
		{"valid", "a: it's\nb:\n  - c: 1\n    d: {e: 1}\n  - [1, 2]\nf: &x\n  g: 1\nh: *x\ni: !t\n  j: 1\n", nil},
		{"valid documents", "a: 1\n---\na: 2\n", nil},
		{"empty", "", nil},
		{"open sequence", "x: 1\na: [1, 2\nb: 3\n", []string{"2: did not find expected ',' or ']'"}},
		{"stray brace", "a: 1\nb: 2\n}\n", []string{"3: did not find expected"}},
		{"open string", "a: 1\nb: \"x\n", []string{"2: found unexpected end of stream"}},
		{"tab", "a:\n\t- b\n", []string{"2: found character that cannot start any token"}},
		{"duplicate keys", "a: 1\nb: 1\na: 2\nb: 2\n", []string{"3: \"a\" already defined", "4: \"b\" already defined"}},
		{"unknown anchor", "a: *x\n", []string{"1: unknown anchor"}},
		{"wrong mapping", "a:\n    b: 1\n", []string{"2: wrong indentation: 4 spaces, want 2"}},
		{"wrong sequence", "a:\n- b\n", []string{"2: wrong indentation: 0 spaces, want 2"}},
		{"wrong item", "a:\n  -   b: 1\n      c: 1\n", []string{"2: wrong indentation: 6 spaces, want 4"}},
		{"error in the second document", "a: 1\n---\nb:\n   c: 1\n", []string{"4: wrong indentation"}},
	})
}

// TestWorkflow verifies the workflow checker.
func TestWorkflow(t *testing.T) {
	const start = "name: a\non: push\njobs:\n  b:\n    runs-on: ubuntu-latest\n"
	checkSamples(t, checkWorkflows, ".github/workflows/a.yml", []sample{
		{"valid", start + "    steps:\n      - run: go version\n", nil},
		{"unknown key", start + "    bogus: 1\n    steps:\n      - run: go version\n", []string{"6: unexpected key \"bogus\""}},
		{"steps is a string", start + "    steps: text\n", []string{"4: \"steps\" section is missing", "6: must be sequence"}},
		{"unknown job", start + "    needs: c\n    steps:\n      - run: go version\n", []string{"4: needs job \"c\""}},
		{"invalid YAML", "name: [\n", []string{"1: could not parse as YAML"}},
		{"no name", strings.TrimPrefix(start, "name: a\n") + "    steps:\n      - run: go version\n", []string{"1: workflow has no name"}},
	})
	t.Run("other YAML file", func(t *testing.T) {
		compareFailures(t, "", checkWorkflows(t.TempDir(), []string{".github/dependabot.yml"}), nil)
	})
}

// TestMarkdown verifies the Markdown checker.
func TestMarkdown(t *testing.T) {
	checkSamples(t, checkMarkdown, "docs/a.md", []sample{
		{"valid", "# A `b`: C_d\n\n## A\n\n## A\n\n[x](#a-b-c_d) [y](a.md#a-1) [z](https://example.com/x#y) ![i](a.md)\n", nil},
		{"code", "# A\n\n```go\n\tx\n```\n\n~~~\n~~~\n\n- b\n\n  ```\n  [x](missing.md)\n  ```\n\n> ```\n> x\n> ```\n\ntext\n\n\tcode\n", nil},
		{"tab", "# A\n\na\tb\n", []string{"3: tab character"}},
		{"heading levels", "# A\n\n### B\n", []string{"3: heading of level 3 after level 1"}},
		{"first heading", "## A\n", []string{"1: heading of level 2 after level 0"}},
		{"open code block", "# A\n\n```\nx\n", []string{"3: code block has no end"}},
		{"open code block without a newline", "# A\n\n```", []string{"3: code block has no end"}},
		{"broken link", "# A\n\ntext\n[x](missing.md)\n", []string{"4: broken link: missing.md"}},
		{"broken image", "# A\n\n![x](missing.png)\n", []string{"3: broken link: missing.png"}},
		{"broken anchor", "# A\n\n[x](#b)\n", []string{"3: no heading #b in docs/a.md"}},
		{"outside", "# A\n\n[x](../../b.md)\n", []string{"3: link leaves the repository"}},
		{"invalid link", "# A\n\n[x](http://[)\n", []string{"3: invalid link"}},
	})
	t.Run("anchor in another file", func(t *testing.T) {
		root := t.TempDir()
		writeSample(t, root, "b.md", "# B\n")
		writeSample(t, root, "a.md", "# A\n\n[x](b.md#b)\n[y](b.md#c)\n")
		compareFailures(t, "a.md", checkMarkdown(root, []string{"a.md"}), []string{"4: no heading #c in b.md"})
		writeSample(t, root, "b.md", "\xff")
		compareFailures(t, "b.md", checkMarkdown(root, []string{"a.md"}), []string{"1: not valid UTF-8", "1: not valid UTF-8"})
	})
}

// TestPlaintext verifies the plain text checker.
func TestPlaintext(t *testing.T) {
	// The checker examines all types of files.
	check := func(root string, files []string) []Failure {
		return checkEach(root, files, func(root, rel string) []Failure { return checkPlaintext(root, []string{rel}) }, ".txt")
	}
	checkSamples(t, check, "a.txt", []sample{
		{"valid", "a\n\n  b\n", nil},
		{"empty", "", nil},
		{"trailing whitespace", "a\nb \nc\t\n", []string{"2: trailing whitespace", "3: trailing whitespace"}},
		{"CRLF", "a\nb\r\n", []string{"2: CR in line ending"}},
		{"CR", "a\rb\n", []string{"1: CR in line ending"}},
		{"no newline at the end", "a\nb", []string{"2: no newline at the end"}},
	})
}

// TestEveryFailureHasLine verifies that each failure of a tree with an error
// for every checker names a file and a line.
func TestEveryFailureHasLine(t *testing.T) {
	root := t.TempDir()
	broken := map[string]string{
		"a.go": "package\n", "a.proto": "x\n", "a.md": "## A\n", "a.json": "x\n", "a.yaml": "a: [\n", "a.cmake": "x\n",
		"a.pem": "x\n", "a.sh": "x\n", "a.xyz": "x\n", "LICENSE": "x \n", ".github/workflows/a.yml": "on: push\n", "go.mod": "x\n",
	}
	for name, content := range broken {
		writeSample(t, root, name, content)
	}
	files, err := discoverFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	failed := map[string]bool{}
	for _, entry := range checkers {
		for _, f := range entry.checker(root, files) {
			failed[f.File] = true
			if f.Line < 1 || f.File == "." || f.File == "" || f.Message == "" {
				t.Errorf("%s: failure without a location: %+v", entry.name, f)
			}
		}
	}
	for name := range broken {
		if !failed[name] {
			t.Errorf("no failure for %s", name)
		}
	}
}
