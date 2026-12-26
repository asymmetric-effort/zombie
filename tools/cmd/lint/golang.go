package lint

import (
	"bytes"
	"errors"
	"go/format"
	"go/scanner"
	"regexp"
	"strconv"
	"strings"
)

// goVetLine matches a problem that go vet reports.
var goVetLine = regexp.MustCompile(`^(?:vet: )?(\S+\.go):(\d+)(?::\d+)?: (.*)$`)

// checkGo checks the format of each Go file, and runs go vet.
func checkGo(root string, files []string) []Failure {
	failures := checkEach(root, files, validateGoFormat, ".go")
	for _, f := range files {
		if hasExtension(f, ".go") {
			return append(failures, runGoVet(root)...)
		}
	}
	return failures
}

// validateGoFormat checks a file with the formatter of gofmt.
func validateGoFormat(root, rel string) []Failure {
	data, failures := readText(root, rel)
	if failures != nil {
		return failures
	}
	formatted, err := format.Source(data)
	if list, ok := errors.AsType[scanner.ErrorList](err); ok {
		for _, e := range list {
			failures = append(failures, Failure{File: rel, Line: e.Pos.Line, Message: "invalid Go: " + e.Msg})
		}
		return failures
	}
	if err != nil {
		return []Failure{fileFailure(rel, "gofmt: "+err.Error())}
	}
	if !bytes.Equal(data, formatted) {
		return []Failure{{File: rel, Line: firstDifference(data, formatted), Message: "file not formatted by gofmt"}}
	}
	return nil
}

// runGoVet runs go vet on all packages, with the end-to-end tests.
func runGoVet(root string) []Failure {
	stdout, stderr, err := defaultCmdRunner(root, "go", "vet", "-tags", "e2e", "./...")
	if err == nil {
		return nil
	}
	output := string(stdout) + string(stderr)
	var failures []Failure
	for line := range strings.Lines(output) {
		line = strings.TrimRight(line, "\n")
		if match := goVetLine.FindStringSubmatch(line); match != nil {
			number, _ := strconv.Atoi(match[2])
			failures = append(failures, Failure{
				File:    strings.TrimPrefix(match[1], "./"),
				Line:    max(number, 1),
				Message: "go vet: " + match[3],
			})
		} else if len(failures) > 0 && strings.HasPrefix(line, "\t") {
			failures[len(failures)-1].Message += " " + strings.TrimSpace(line)
		}
	}
	if failures == nil {
		return []Failure{fileFailure("go.mod", "go vet failed: "+strings.TrimSpace(output)+" "+err.Error())}
	}
	return failures
}

func init() {
	registerChecker("go", checkGo)
}
