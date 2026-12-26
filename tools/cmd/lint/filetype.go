package lint

import (
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// knownExtensions maps file extensions to a human-readable category.
// Every file in the repo must match one of these (or a base-name rule)
// or the lint will fail.
var knownExtensions = map[string]string{
	".go":           "go",
	".mod":          "go-mod",
	".sum":          "go-sum",
	".proto":        "protobuf",
	".md":           "markdown",
	".json":         "json",
	".yaml":         "yaml",
	".yml":          "yaml",
	".txt":          "plaintext",
	".clang-format": "yaml",
	".clang-tidy":   "yaml",
	".h":            "cpp",
	".hpp":          "cpp",
	".cpp":          "cpp",
	".cc":           "cpp",
	".cxx":          "cpp",
	".cmake":        "cmake",
	".pem":          "certificate",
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

// knownDirectoryPrefixes gives a category to the files in certain directories.
// The first match applies, so a directory comes before its parent.
var knownDirectoryPrefixes = []struct {
	prefix   string
	category string
}{
	{".github/workflows/", "workflow"},
	{".github/", "github"},
}

// fileCategory returns the lint category for a file, or "" if it is unknown.
func fileCategory(rel string) string {
	base := filepath.Base(rel)

	// Check exact basename matches first.
	if cat, ok := knownBasenames[base]; ok {
		return cat
	}

	// Check directory-based rules.
	for _, directory := range knownDirectoryPrefixes {
		if strings.HasPrefix(rel, directory.prefix) {
			return directory.category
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

// checkCertificates validates .pem files for UTF-8 encoding and valid PEM format.
func checkCertificates(root string, files []string) []Failure {
	var pemFiles []string
	for _, f := range files {
		if hasExtension(f, ".pem") {
			pemFiles = append(pemFiles, f)
		}
	}
	if len(pemFiles) == 0 {
		return nil
	}

	var failures []Failure
	for _, f := range pemFiles {
		failures = append(failures, validatePEM(root, f)...)
	}
	return failures
}

// validatePEM checks that a file is valid UTF-8 and contains at least one
// PEM block.
func validatePEM(root, rel string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return []Failure{{File: rel, Message: "cannot read file: " + err.Error()}}
	}
	if !utf8.Valid(data) {
		return []Failure{{File: rel, Message: "file is not valid UTF-8"}}
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return []Failure{{File: rel, Message: "no valid PEM block found"}}
	}
	return nil
}

func init() {
	registerChecker("filetype", checkFiletypes)
	registerChecker("certificate", checkCertificates)
}
