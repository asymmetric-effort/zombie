package lint

import (
	"bytes"
	"encoding/json"
	"errors"
)

// checkJSON validates the syntax and the format of JSON files.
func checkJSON(root string, files []string) []Failure {
	return checkEach(root, files, validateJSON, ".json")
}

// validateJSON checks that a file is valid JSON with an indentation of two
// spaces and one newline at the end.
func validateJSON(root, rel string) []Failure {
	data, failures := readText(root, rel)
	if failures != nil {
		return failures
	}

	var formatted bytes.Buffer
	if err := json.Indent(&formatted, bytes.TrimSpace(data), "", "  "); err != nil {
		line := lineAt(data, len(data))
		if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
			// The offset is in the trimmed data and after the wrong byte.
			start := len(data) - len(bytes.TrimLeft(data, " \t\r\n"))
			line = lineAt(data, start+int(syntax.Offset)-1)
		}
		return []Failure{{File: rel, Line: line, Message: "invalid JSON: " + err.Error()}}
	}
	formatted.WriteByte('\n')

	if bytes.Equal(data, formatted.Bytes()) {
		return nil
	}
	return []Failure{{
		File:    rel,
		Line:    firstDifference(data, formatted.Bytes()),
		Message: "wrong JSON format (use an indentation of two spaces)",
	}}
}

// firstDifference returns the first line that differs between a and b.
func firstDifference(a, b []byte) int {
	offset := 0
	for offset < len(a) && offset < len(b) && a[offset] == b[offset] {
		offset++
	}
	return lineAt(a, offset)
}

func init() {
	registerChecker("json", checkJSON)
}
