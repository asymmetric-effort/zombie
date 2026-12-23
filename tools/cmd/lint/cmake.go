package lint

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// checkCMake validates CMakeLists.txt files for basic correctness.
func checkCMake(root string, files []string) []Failure {
	var cmakeFiles []string
	for _, f := range files {
		base := filepath.Base(f)
		if base == "CMakeLists.txt" || hasExtension(f, ".cmake") {
			cmakeFiles = append(cmakeFiles, f)
		}
	}
	if len(cmakeFiles) == 0 {
		return nil
	}

	var failures []Failure
	for _, f := range cmakeFiles {
		failures = append(failures, validateCMakeFile(root, f)...)
	}
	return failures
}

// validateCMakeFile checks a single CMake file for common issues.
func validateCMakeFile(root, rel string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return []Failure{{File: rel, Message: "cannot read file: " + err.Error()}}
	}

	if !utf8.Valid(data) {
		return []Failure{{File: rel, Message: "file is not valid UTF-8"}}
	}

	var failures []Failure
	lines := strings.Split(string(data), "\n")

	// Track parentheses balance.
	parenDepth := 0
	for i, line := range lines {
		lineNo := i + 1
		for _, ch := range line {
			if ch == '(' {
				parenDepth++
			} else if ch == ')' {
				parenDepth--
				if parenDepth < 0 {
					failures = append(failures, Failure{
						File:    rel,
						Line:    lineNo,
						Message: "unbalanced parenthesis: extra closing ')'",
					})
					parenDepth = 0
				}
			}
		}

		// Check for tabs.
		if strings.Contains(line, "\t") {
			failures = append(failures, Failure{
				File:    rel,
				Line:    lineNo,
				Message: "tab character found (use spaces)",
			})
		}
	}

	if parenDepth > 0 {
		failures = append(failures, Failure{
			File:    rel,
			Message: "unbalanced parentheses: unclosed '('",
		})
	}

	// CMakeLists.txt must have cmake_minimum_required.
	if filepath.Base(rel) == "CMakeLists.txt" {
		content := strings.ToLower(string(data))
		if !strings.Contains(content, "cmake_minimum_required") {
			failures = append(failures, Failure{
				File:    rel,
				Message: "missing cmake_minimum_required()",
			})
		}
		if !strings.Contains(content, "project") {
			failures = append(failures, Failure{
				File:    rel,
				Message: "missing project() command",
			})
		}
	}

	return failures
}

func init() {
	registerChecker("cmake", checkCMake)
}
