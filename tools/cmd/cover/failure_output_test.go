package cover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGoCoverageReportsFailedTest verifies that the error for a failed test has
// the name of the test, its file and line, and its message.
func TestGoCoverageReportsFailedTest(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod":    "module failing\n\ngo 1.27\n",
		"x.go":      "package failing\n",
		"x_test.go": "package failing\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Error(\"the reason\") }\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, _, err := runGoCoverage(root)
	if err == nil {
		t.Fatal("a failed test gave no error")
	}
	for _, want := range []string{"TestBroken", "x_test.go:5", "the reason"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not contain %q: %v", want, err)
		}
	}
}
