package changes

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// TestFileType verifies file classification.
func TestFileType(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{".github/workflows/ci.yaml", "workflow"},
		{"README.md", "markdown"},
		{"ROADMAP.md", "markdown"},
		{"main.go", "go"},
		{"internal/cfg/cfg.go", "go"},
		{"libcoffin/src/container.cpp", "cpp"},
		{"libcoffin/include/container.h", "cpp"},
		{"libcoffin/test/test_container.cc", "cpp"},
		{"src/main.h", "cpp"},
		{"src/main.cxx", "cpp"},
		{"config.json", "other"},
		{"data.yaml", "other"},
		{"random.xyz", "other"},
	}

	for _, tt := range tests {
		got := fileType(tt.path)
		if got != tt.want {
			t.Errorf("fileType(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

// TestSelectStagesGoOnly verifies Go-only changes select correct stages.
func TestSelectStagesGoOnly(t *testing.T) {
	files := []string{"internal/cfg/cfg.go", "tools/cmd/lint.go"}
	stages := selectStages(files)

	names := stageNames(stages)
	assertContains(t, names, "lint:go")
	assertContains(t, names, "test:go")
	assertContains(t, names, "build")
	assertContains(t, names, "e2e")
	assertNotContains(t, names, "lint:all")
	assertNotContains(t, names, "test:all")
}

// TestSelectStagesMarkdownOnly verifies Markdown-only changes are lint only.
func TestSelectStagesMarkdownOnly(t *testing.T) {
	files := []string{"README.md", "docs/guide.md"}
	stages := selectStages(files)

	names := stageNames(stages)
	assertContains(t, names, "lint:markdown")
	assertNotContains(t, names, "build")
	assertNotContains(t, names, "e2e")
	assertNotContains(t, names, "test:go")
}

// TestSelectStagesWorkflowOnly verifies workflow changes are lint only.
func TestSelectStagesWorkflowOnly(t *testing.T) {
	files := []string{".github/workflows/ci.yaml"}
	stages := selectStages(files)

	names := stageNames(stages)
	assertContains(t, names, "lint:workflow")
	assertNotContains(t, names, "build")
}

// TestSelectStagesCppChanges verifies C++ changes include Go tests.
func TestSelectStagesCppChanges(t *testing.T) {
	files := []string{"libcoffin/src/container.cpp"}
	stages := selectStages(files)

	names := stageNames(stages)
	assertContains(t, names, "lint:cpp")
	assertContains(t, names, "test:cpp")
	assertContains(t, names, "test:go")
	assertContains(t, names, "build")
	assertContains(t, names, "e2e")
}

// TestSelectStagesOtherTriggersAll verifies other file types trigger all stages.
func TestSelectStagesOtherTriggersAll(t *testing.T) {
	files := []string{"config.json"}
	stages := selectStages(files)

	names := stageNames(stages)
	assertContains(t, names, "lint:all")
	assertContains(t, names, "test:all")
	assertContains(t, names, "build")
	assertContains(t, names, "e2e")
}

// TestSelectStagesMixed verifies mixed changes.
func TestSelectStagesMixed(t *testing.T) {
	files := []string{"main.go", "README.md"}
	stages := selectStages(files)

	names := stageNames(stages)
	assertContains(t, names, "lint:go")
	assertContains(t, names, "lint:markdown")
	assertContains(t, names, "test:go")
	assertContains(t, names, "build")
}

// TestSelectStagesEmpty verifies no stages for empty file list.
func TestSelectStagesEmpty(t *testing.T) {
	stages := selectStages(nil)
	if len(stages) != 0 {
		t.Errorf("expected 0 stages, got %d", len(stages))
	}
}

// TestStageFilesAreSorted verifies that files in each stage are sorted.
func TestStageFilesAreSorted(t *testing.T) {
	files := []string{"z.go", "a.go", "m.go"}
	stages := selectStages(files)

	for _, s := range stages {
		for i := 1; i < len(s.Files); i++ {
			if s.Files[i] < s.Files[i-1] {
				t.Errorf("stage %s: files not sorted: %v", s.Name, s.Files)
				break
			}
		}
	}
}

func stageNames(stages []Stage) []string {
	names := make([]string, len(stages))
	for i, s := range stages {
		names[i] = s.Name
	}
	return names
}

func assertContains(t *testing.T, names []string, want string) {
	t.Helper()
	for _, n := range names {
		if n == want {
			return
		}
	}
	t.Errorf("expected stage %q in %v", want, names)
}

func assertNotContains(t *testing.T, names []string, unwanted string) {
	t.Helper()
	for _, n := range names {
		if n == unwanted {
			t.Errorf("unexpected stage %q in %v", unwanted, names)
			return
		}
	}
}

// TestChangedFilesMockSuccess verifies changedFiles with mock git diff.
func TestChangedFilesMockSuccess(t *testing.T) {
	orig := gitDiffRunner
	defer func() { gitDiffRunner = orig }()
	gitDiffRunner = func(root, commit string) ([]byte, error) { return []byte("main.go\nREADME.md\n"), nil }
	files, err := changedFiles("/tmp", "abc123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
}

// TestChangedFilesMockEmpty verifies changedFiles with no changes.
func TestChangedFilesMockEmpty(t *testing.T) {
	orig := gitDiffRunner
	defer func() { gitDiffRunner = orig }()
	gitDiffRunner = func(root, commit string) ([]byte, error) { return []byte(""), nil }
	files, err := changedFiles("/tmp", "abc123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if files != nil {
		t.Errorf("expected nil, got %v", files)
	}
}

// TestChangedFilesMockExitError verifies changedFiles with ExitError.
func TestChangedFilesMockExitError(t *testing.T) {
	orig := gitDiffRunner
	defer func() { gitDiffRunner = orig }()
	gitDiffRunner = func(root, commit string) ([]byte, error) {
		return nil, &exec.ExitError{Stderr: []byte("bad ref")}
	}
	_, err := changedFiles("/tmp", "badref")
	if err == nil || !strings.Contains(err.Error(), "invalid commit reference") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestChangedFilesMockGenericError verifies changedFiles with generic error.
func TestChangedFilesMockGenericError(t *testing.T) {
	orig := gitDiffRunner
	defer func() { gitDiffRunner = orig }()
	gitDiffRunner = func(root, commit string) ([]byte, error) { return nil, fmt.Errorf("command not found") }
	_, err := changedFiles("/tmp", "abc123")
	if err == nil || !strings.Contains(err.Error(), "running git diff") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockNoChanges verifies Run with no changed files.
func TestRunMockNoChanges(t *testing.T) {
	orig := gitDiffRunner
	defer func() { gitDiffRunner = orig }()
	gitDiffRunner = func(root, commit string) ([]byte, error) { return []byte(""), nil }
	err := Run("/tmp", "abc123")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockWithChanges verifies Run prints stages.
func TestRunMockWithChanges(t *testing.T) {
	orig := gitDiffRunner
	defer func() { gitDiffRunner = orig }()
	gitDiffRunner = func(root, commit string) ([]byte, error) { return []byte("main.go\nREADME.md\n"), nil }
	err := Run("/tmp", "abc123")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestRunMockError verifies Run returns error from changedFiles.
func TestRunMockError(t *testing.T) {
	orig := gitDiffRunner
	defer func() { gitDiffRunner = orig }()
	gitDiffRunner = func(root, commit string) ([]byte, error) { return nil, fmt.Errorf("git failed") }
	err := Run("/tmp", "abc123")
	if err == nil {
		t.Error("expected error")
	}
}

// TestDefaultGitDiffInvalidRepo verifies defaultGitDiff handles errors.
func TestDefaultGitDiffInvalidRepo(t *testing.T) {
	dir := t.TempDir()
	_, err := defaultGitDiff(dir, "HEAD~1")
	if err == nil {
		t.Error("expected error for non-git directory")
	}
}
