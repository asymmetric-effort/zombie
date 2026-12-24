// Package changes implements the changes subcommand, which compares current
// code with a base commit and selects the minimum CI stages needed.
package changes

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// GitDiffFunc returns changed file names between commit and HEAD.
type GitDiffFunc func(root, commit string) ([]byte, error)

// gitDiffRunner is the function used to get changed files.
var gitDiffRunner GitDiffFunc = defaultGitDiff

// defaultGitDiff executes git diff --name-only.
func defaultGitDiff(root, commit string) ([]byte, error) {
	cmd := exec.Command("git", "diff", "--name-only", commit, "HEAD")
	cmd.Dir = root
	return cmd.Output()
}

// Stage represents a CI stage that needs to run.
type Stage struct {
	// Name is the human-readable stage name.
	Name string
	// Files lists the files relevant to this stage.
	Files []string
}

// Run analyzes the diff between the given commit and HEAD, classifies each
// changed file, and prints the minimum CI stages needed.  It returns an
// error if the commit reference is invalid or git fails.
func Run(root string, commit string) error {
	files, err := changedFiles(root, commit)
	if err != nil {
		return err
	}

	if len(files) == 0 {
		fmt.Fprintln(os.Stdout, "changes: no files changed")
		return nil
	}

	stages := selectStages(files)

	for _, s := range stages {
		fmt.Fprintf(os.Stdout, "stage: %s\n", s.Name)
		for _, f := range s.Files {
			fmt.Fprintf(os.Stdout, "  %s\n", f)
		}
	}
	return nil
}

// changedFiles returns the list of files changed between commit and HEAD.
func changedFiles(root string, commit string) ([]string, error) {
	out, err := gitDiffRunner(root, commit)
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("invalid commit reference %q: %s", commit, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("running git diff: %w", err)
	}

	text := strings.TrimSpace(string(out))
	if text == "" {
		return nil, nil
	}

	return strings.Split(text, "\n"), nil
}

// fileType classifies a file path into a change category.
func fileType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))

	// GitHub workflows.
	if strings.HasPrefix(path, ".github/workflows/") {
		return "workflow"
	}

	// Markdown.
	if ext == ".md" {
		return "markdown"
	}

	// Go source.
	if ext == ".go" {
		return "go"
	}

	// C++ in libcoffin.
	if strings.HasPrefix(path, "libcoffin/") {
		switch ext {
		case ".h", ".hpp", ".cpp", ".cc", ".cxx":
			return "cpp"
		}
	}

	// C++ outside libcoffin still counts as cpp.
	switch ext {
	case ".h", ".hpp", ".cpp", ".cc", ".cxx":
		return "cpp"
	}

	return "other"
}

// selectStages determines the minimum set of CI stages based on changed files.
func selectStages(files []string) []Stage {
	// Classify files.
	grouped := make(map[string][]string)
	for _, f := range files {
		t := fileType(f)
		grouped[t] = append(grouped[t], f)
	}

	// Track which stages are needed.
	needLintMarkdown := false
	needLintWorkflow := false
	needLintGo := false
	needLintCpp := false
	needLintAll := false

	needTestGo := false
	needTestCpp := false
	needTestAll := false

	needBuildE2E := false

	var lintGoFiles []string
	var lintCppFiles []string
	var lintMarkdownFiles []string
	var lintWorkflowFiles []string
	var lintAllFiles []string

	var testGoFiles []string
	var testCppFiles []string
	var buildFiles []string

	for typ, typFiles := range grouped {
		switch typ {
		case "markdown":
			needLintMarkdown = true
			lintMarkdownFiles = append(lintMarkdownFiles, typFiles...)

		case "workflow":
			needLintWorkflow = true
			lintWorkflowFiles = append(lintWorkflowFiles, typFiles...)

		case "go":
			needLintGo = true
			needTestGo = true
			needBuildE2E = true
			lintGoFiles = append(lintGoFiles, typFiles...)
			testGoFiles = append(testGoFiles, typFiles...)
			buildFiles = append(buildFiles, typFiles...)

		case "cpp":
			needLintCpp = true
			needTestCpp = true
			needTestGo = true
			needBuildE2E = true
			lintCppFiles = append(lintCppFiles, typFiles...)
			testCppFiles = append(testCppFiles, typFiles...)
			testGoFiles = append(testGoFiles, typFiles...)
			buildFiles = append(buildFiles, typFiles...)

		default: // "other"
			needLintAll = true
			needTestAll = true
			needBuildE2E = true
			lintAllFiles = append(lintAllFiles, typFiles...)
			buildFiles = append(buildFiles, typFiles...)
		}
	}

	var stages []Stage

	// Lint stages.
	if needLintAll {
		// All linters on all files supersedes individual lint stages.
		allFiles := make([]string, 0, len(files))
		allFiles = append(allFiles, files...)
		sort.Strings(allFiles)
		stages = append(stages, Stage{Name: "lint:all", Files: allFiles})
	} else {
		if needLintMarkdown {
			sort.Strings(lintMarkdownFiles)
			stages = append(stages, Stage{Name: "lint:markdown", Files: lintMarkdownFiles})
		}
		if needLintWorkflow {
			sort.Strings(lintWorkflowFiles)
			stages = append(stages, Stage{Name: "lint:workflow", Files: lintWorkflowFiles})
		}
		if needLintGo {
			sort.Strings(lintGoFiles)
			stages = append(stages, Stage{Name: "lint:go", Files: lintGoFiles})
		}
		if needLintCpp {
			sort.Strings(lintCppFiles)
			stages = append(stages, Stage{Name: "lint:cpp", Files: lintCppFiles})
		}
	}

	// Test stages.
	if needTestAll {
		allTestFiles := make([]string, 0, len(files))
		allTestFiles = append(allTestFiles, files...)
		sort.Strings(allTestFiles)
		stages = append(stages, Stage{Name: "test:all", Files: allTestFiles})
	} else {
		if needTestCpp {
			sort.Strings(testCppFiles)
			stages = append(stages, Stage{Name: "test:cpp", Files: testCppFiles})
		}
		if needTestGo {
			sort.Strings(testGoFiles)
			stages = append(stages, Stage{Name: "test:go", Files: testGoFiles})
		}
	}

	// Build and e2e.
	if needBuildE2E {
		sort.Strings(buildFiles)
		stages = append(stages, Stage{Name: "build", Files: buildFiles})
		stages = append(stages, Stage{Name: "e2e", Files: buildFiles})
	}

	return stages
}
