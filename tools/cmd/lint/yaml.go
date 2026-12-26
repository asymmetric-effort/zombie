package lint

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v4"
)

// yamlIndent is the number of spaces of one level in a YAML file.
const yamlIndent = 2

// yamlGrammarErrors has the messages of the errors for which the YAML package
// reports a line that starts at 0. Its other errors start at 1.
var yamlGrammarErrors = []string{
	"did not find expected <",
	"did not find expected node content",
	"did not find expected '-' indicator",
	"did not find expected key",
	"did not find expected ',' or",
	"found undefined tag handle",
	"found duplicate",
	"found incompatible",
}

// checkYAML validates the syntax and the format of YAML files.
func checkYAML(root string, files []string) []Failure {
	return checkEach(root, files, validateYAML, ".yaml", ".yml", ".clang-format", ".clang-tidy")
}

// validateYAML checks that a file is valid YAML without duplicate keys, and
// that each level has an indentation of two spaces.
func validateYAML(root, rel string) []Failure {
	data, failures := readText(root, rel)
	if failures != nil {
		return failures
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var document yaml.Node
		err := decoder.Decode(&document)
		if errors.Is(err, io.EOF) {
			return failures
		}
		if err != nil {
			return append(failures, yamlFailures(rel, err)...)
		}
		// Only a conversion to a Go value finds duplicate keys.
		var value any
		if err := document.Decode(&value); err != nil {
			failures = append(failures, yamlFailures(rel, err)...)
		}
		for _, content := range document.Content {
			failures = append(failures, checkYAMLIndent(rel, content, 1)...)
		}
	}
}

// yamlFailures converts an error of the YAML package into failures.
func yamlFailures(rel string, err error) []Failure {
	if parser, ok := errors.AsType[*yaml.ParserError](err); ok {
		line := parser.Line
		for _, message := range yamlGrammarErrors {
			if strings.HasPrefix(parser.Message, message) {
				line++
				break
			}
		}
		return []Failure{{File: rel, Line: max(line, 1), Message: "invalid YAML: " + parser.Message}}
	}
	if types, ok := errors.AsType[*yaml.TypeError](err); ok {
		var failures []Failure
		for _, e := range types.Errors {
			failures = append(failures, Failure{File: rel, Line: e.Line, Message: "invalid YAML: " + e.Err.Error()})
		}
		return failures
	}
	return []Failure{fileFailure(rel, "invalid YAML: "+err.Error())}
}

// checkYAMLIndent checks the column of a node, and of the nodes in it. Only
// mappings and sequences in block style have an indentation. The column of a
// node with an anchor or a tag is that of the anchor or the tag.
func checkYAMLIndent(rel string, node *yaml.Node, column int) []Failure {
	block := node.Kind == yaml.MappingNode || node.Kind == yaml.SequenceNode
	if !block || node.Style&yaml.FlowStyle != 0 {
		return nil
	}
	var failures []Failure
	if node.Anchor != "" || node.Style&yaml.TaggedStyle != 0 {
		column = node.Column
	}
	if node.Column != column {
		failures = append(failures, Failure{
			File:    rel,
			Line:    node.Line,
			Message: fmt.Sprintf("wrong indentation: %d spaces, want %d", node.Column-1, column-1),
		})
	}
	for _, content := range node.Content {
		failures = append(failures, checkYAMLIndent(rel, content, node.Column+yamlIndent)...)
	}
	return failures
}

func init() {
	registerChecker("yaml", checkYAML)
}
