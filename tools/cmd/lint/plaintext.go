package lint

import "strings"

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
	data, failures := readText(root, rel)
	if failures != nil {
		return failures
	}
	number := 0
	for line := range strings.Lines(string(data)) {
		number++
		line = strings.TrimSuffix(line, "\n")
		if strings.Contains(line, "\r") {
			failures = append(failures, Failure{File: rel, Line: number, Message: "CR in line ending (use LF only)"})
		}
		line = strings.TrimRight(line, "\r")
		if strings.TrimRight(line, " \t") != line {
			failures = append(failures, Failure{File: rel, Line: number, Message: "trailing whitespace"})
		}
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		failures = append(failures, Failure{File: rel, Line: number, Message: "no newline at the end of the file"})
	}
	return failures
}

func init() {
	registerChecker("plaintext", checkPlaintext)
}
