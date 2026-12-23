package lint

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// checkPlaintext validates all text files for UTF-8 encoding, LF line
// endings, and trailing whitespace.
func checkPlaintext(root string, files []string) []Failure {
	var failures []Failure
	for _, f := range files {
		if isBinaryFile(root, f) {
			continue
		}
		failures = append(failures, validatePlaintext(root, f)...)
	}
	return failures
}

// validatePlaintext checks encoding, line endings, and trailing spaces.
func validatePlaintext(root, rel string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return []Failure{{File: rel, Message: "cannot read file: " + err.Error()}}
	}

	var failures []Failure

	// UTF-8 check.
	if !utf8.Valid(data) {
		failures = append(failures, Failure{
			File:    rel,
			Message: "file is not valid UTF-8",
		})
		return failures // Other checks meaningless if not UTF-8.
	}

	content := string(data)

	// CRLF check.
	if strings.Contains(content, "\r\n") {
		failures = append(failures, Failure{
			File:    rel,
			Message: "file contains CRLF line endings (use LF only)",
		})
	} else if strings.Contains(content, "\r") {
		failures = append(failures, Failure{
			File:    rel,
			Message: "file contains CR line endings (use LF only)",
		})
	}

	// Trailing whitespace check (per line).
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lineNo := i + 1
		// Skip the last empty line (common for files ending with newline).
		if i == len(lines)-1 && line == "" {
			continue
		}
		trimmed := strings.TrimRight(line, " \t")
		if trimmed != line {
			failures = append(failures, Failure{
				File:    rel,
				Line:    lineNo,
				Message: "trailing whitespace",
			})
		}
	}

	return failures
}

func init() {
	registerChecker("plaintext", checkPlaintext)
}
