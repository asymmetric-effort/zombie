package lint

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// checkMarkdown validates Markdown files for basic issues.
func checkMarkdown(root string, files []string) []Failure {
	var mdFiles []string
	for _, f := range files {
		if hasExtension(f, ".md") {
			mdFiles = append(mdFiles, f)
		}
	}
	if len(mdFiles) == 0 {
		return nil
	}

	var failures []Failure
	for _, f := range mdFiles {
		failures = append(failures, validateMarkdown(root, f)...)
	}
	return failures
}

// validateMarkdown performs basic validation on a Markdown file.
func validateMarkdown(root, rel string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return []Failure{{File: rel, Message: "cannot read file: " + err.Error()}}
	}

	if !utf8.Valid(data) {
		return []Failure{{File: rel, Message: "file is not valid UTF-8"}}
	}

	var failures []Failure
	lines := strings.Split(string(data), "\n")

	inFencedBlock := false
	for i, line := range lines {
		lineNo := i + 1

		// Track fenced code blocks (``` or ~~~).
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFencedBlock = !inFencedBlock
			continue
		}

		// Skip checks inside fenced code blocks.
		if inFencedBlock {
			continue
		}

		// Skip indented code blocks (4+ spaces of indentation).
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			// Could be an indented code block.  To distinguish from
			// regular nested lists we check if the previous non-empty
			// line was blank or also indented.  For simplicity, skip
			// tab checks for lines starting with a tab (they are
			// likely indented code blocks).
			if strings.HasPrefix(line, "\t") {
				continue
			}
		}

		// Check for trailing whitespace (except blank lines).
		if strings.TrimRight(line, " \t") != line && strings.TrimSpace(line) != "" {
			// Markdown allows two trailing spaces for <br>.
			stripped := strings.TrimRight(line, " ")
			trailingSpaces := len(line) - len(stripped)
			if trailingSpaces != 2 {
				failures = append(failures, Failure{
					File:    rel,
					Line:    lineNo,
					Message: "trailing whitespace",
				})
			}
		}

		// Check for hard tabs (outside code blocks).
		if strings.Contains(line, "\t") {
			failures = append(failures, Failure{
				File:    rel,
				Line:    lineNo,
				Message: "tab character found (use spaces)",
			})
		}
	}

	return failures
}

func init() {
	registerChecker("markdown", checkMarkdown)
}
