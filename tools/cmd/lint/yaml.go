package lint

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// checkYAML validates YAML files for common syntax issues.
// Since Go's standard library has no YAML parser, we perform basic
// structural checks.
func checkYAML(root string, files []string) []Failure {
	var yamlFiles []string
	for _, f := range files {
		if hasExtension(f, ".yaml", ".yml") {
			yamlFiles = append(yamlFiles, f)
		}
	}
	if len(yamlFiles) == 0 {
		return nil
	}

	var failures []Failure
	for _, f := range yamlFiles {
		failures = append(failures, validateYAML(root, f)...)
	}
	return failures
}

// validateYAML performs basic validation on a YAML file.
func validateYAML(root, rel string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return []Failure{{File: rel, Message: "cannot read file: " + err.Error()}}
	}

	if !utf8.Valid(data) {
		return []Failure{{File: rel, Message: "file is not valid UTF-8"}}
	}

	content := string(data)
	lines := strings.Split(content, "\n")

	var failures []Failure
	for i, line := range lines {
		lineNo := i + 1

		// YAML forbids tabs for indentation.
		if len(line) > 0 {
			leadingSpaces := 0
			for _, ch := range line {
				if ch == ' ' {
					leadingSpaces++
				} else {
					break
				}
			}
			if leadingSpaces < len(line) && line[leadingSpaces] != '\t' {
				// Fine — spaces used.
			} else if strings.HasPrefix(line, "\t") || (leadingSpaces > 0 && leadingSpaces < len(line) && line[leadingSpaces] == '\t') {
				failures = append(failures, Failure{
					File:    rel,
					Line:    lineNo,
					Message: "tab character in indentation (YAML requires spaces)",
				})
			}
		}

		// Check for unbalanced quotes (simple heuristic).
		if countChar(line, '\'')%2 != 0 {
			// Allow lines that contain contractions or are part of
			// multi-line strings.  Only flag obviously broken ones.
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "#") && !strings.Contains(trimmed, "don't") &&
				!strings.Contains(trimmed, "it's") && !strings.Contains(trimmed, "can't") {
				// Only flag if it's a key-value or block header line.
				if strings.Contains(trimmed, ":") || strings.HasPrefix(trimmed, "-") {
					failures = append(failures, Failure{
						File:    rel,
						Line:    lineNo,
						Message: "possibly unbalanced single quotes",
					})
				}
			}
		}
	}

	return failures
}

// countChar counts occurrences of ch in s.
func countChar(s string, ch rune) int {
	n := 0
	for _, c := range s {
		if c == ch {
			n++
		}
	}
	return n
}

func init() {
	registerChecker("yaml", checkYAML)
}
