package lint

import (
	"path/filepath"
	"strings"
)

// knownExtensions maps file extensions to a human-readable category.
// Every file in the repo must match one of these (or a base-name rule)
// or the lint will fail.
var knownExtensions = map[string]string{
	".go":    "go",
	".mod":   "go-mod",
	".sum":   "go-sum",
	".proto": "protobuf",
	".md":    "markdown",
	".json":  "json",
	".yaml":  "yaml",
	".yml":   "yaml",
	".txt":   "plaintext",
	".h":     "cpp",
	".hpp":   "cpp",
	".cpp":   "cpp",
	".cc":    "cpp",
	".cxx":   "cpp",
	".cmake": "cmake",
}

// knownBasenames maps exact file base names to a category.
var knownBasenames = map[string]string{
	"CMakeLists.txt": "cmake",
	"LICENSE":        "license",
	".gitignore":     "gitignore",
	"Dockerfile":     "dockerfile",
	"go.mod":         "go-mod",
	"go.sum":         "go-sum",
}

// knownDirectoryPrefixes maps directory prefixes to categories,
// allowing files in certain directories to be recognized.
var knownDirectoryPrefixes = map[string]string{
	".github/workflows/": "workflow",
	".github/":           "github",
}

// fileCategory returns the lint category for a file, or "" if it is unknown.
func fileCategory(rel string) string {
	base := filepath.Base(rel)

	// Check exact basename matches first.
	if cat, ok := knownBasenames[base]; ok {
		return cat
	}

	// Check directory-based rules.
	for prefix, cat := range knownDirectoryPrefixes {
		if strings.HasPrefix(rel, prefix) {
			return cat
		}
	}

	// Check extension.
	ext := strings.ToLower(filepath.Ext(rel))
	if cat, ok := knownExtensions[ext]; ok {
		return cat
	}

	return ""
}

// checkFiletypes verifies that every file in the repo has a registered
// category.  Files with no known type cause a failure.
func checkFiletypes(root string, files []string) []Failure {
	var failures []Failure
	for _, f := range files {
		if fileCategory(f) == "" {
			failures = append(failures, Failure{
				File:    f,
				Message: "unknown file type: no linter registered",
			})
		}
	}
	return failures
}

func init() {
	registerChecker("filetype", checkFiletypes)
}
