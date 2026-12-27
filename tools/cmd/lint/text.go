package lint

import (
	"bytes"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// fileFailure returns a failure that applies to a whole file. It has line 1,
// because every failure has a line.
func fileFailure(rel, message string) Failure {
	return Failure{File: rel, Line: 1, Message: message}
}

// readText reads a UTF-8 file. If this fails, it returns the failure.
func readText(root, rel string) ([]byte, []Failure) {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return nil, []Failure{fileFailure(rel, "cannot read file: "+err.Error())}
	}
	if !utf8.Valid(data) {
		return nil, []Failure{fileFailure(rel, "file is not valid UTF-8")}
	}
	return data, nil
}

// lineAt returns the 1-based line of a byte offset in data.
func lineAt(data []byte, offset int) int {
	return bytes.Count(data[:min(max(offset, 0), len(data))], []byte("\n")) + 1
}

// checkEach applies check to each file that has one of the extensions.
func checkEach(root string, files []string, check func(root, rel string) []Failure, exts ...string) []Failure {
	var failures []Failure
	for _, f := range files {
		if hasExtension(f, exts...) {
			failures = append(failures, check(root, f)...)
		}
	}
	return failures
}
