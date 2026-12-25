package yamlschema

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// KnownVersions lists the schema versions that this package understands.
var KnownVersions = []int{1}

// Errors returned by Parse.
var (
	ErrEmpty          = errors.New("yamlschema: file is empty")
	ErrNotUTF8        = errors.New("yamlschema: file is not valid UTF-8")
	ErrNoVersion      = errors.New("yamlschema: first line must be 'version: <number>'")
	ErrUnknownVersion = errors.New("yamlschema: unknown schema version")
)

// Node represents a parsed YAML node. It can be a scalar value, a
// mapping (keys to child nodes), or a sequence of child nodes.
type Node struct {
	// Value holds the scalar string value. Empty for mappings and
	// sequences.
	Value []byte

	// Children holds named children for mapping nodes, in insertion
	// order.
	Children []*NamedNode

	// Items holds unnamed children for sequence nodes.
	Items []*Node

	// Line is the one-based line number where this node starts.
	Line int
}

// NamedNode pairs a key with a node in a mapping.
type NamedNode struct {
	Key  []byte
	Node *Node
}

// Get returns the child node for the given key, or nil.
func (n *Node) Get(key string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if string(c.Key) == key {
			return c.Node
		}
	}
	return nil
}

// GetValue returns the scalar string value of the child at key, or
// empty.
func (n *Node) GetValue(key string) string {
	child := n.Get(key)
	if child == nil {
		return ""
	}
	return string(child.Value)
}

// IsScalar reports whether the node is a scalar value.
func (n *Node) IsScalar() bool {
	return n != nil && len(n.Children) == 0 && len(n.Items) == 0
}

// parsedLine holds a line's indentation level, key and value.
type parsedLine struct {
	indent int
	key    string
	value  string
	seq    bool // true when the line starts with "- "
	lineNo int
}

// Parse parses YAML content and validates the schema version on the
// first line.
func Parse(data []byte) (*Node, error) {
	if len(data) == 0 {
		return nil, ErrEmpty
	}
	if !utf8.Valid(data) {
		return nil, ErrNotUTF8
	}

	lines := strings.Split(string(data), "\n")

	// Find the first non-empty, non-comment line.
	firstLine := ""
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// Strip inline comment.
		if idx := findInlineComment(trimmed); idx >= 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		firstLine = trimmed
		break
	}

	if firstLine == "" {
		return nil, ErrNoVersion
	}

	// The first meaningful line must be "version: <number>".
	if !strings.HasPrefix(firstLine, "version:") {
		return nil, ErrNoVersion
	}

	vStr := strings.TrimSpace(strings.TrimPrefix(firstLine, "version:"))
	version, ok := parseIntSimple(vStr)
	if !ok {
		return nil, ErrNoVersion
	}

	known := false
	for _, v := range KnownVersions {
		if v == version {
			known = true
			break
		}
	}
	if !known {
		return nil, fmt.Errorf("%w: %d", ErrUnknownVersion, version)
	}

	// Parse the full document.
	pLines := tokenize(lines)
	root := buildTree(pLines, 0, len(pLines), -1)
	return root, nil
}

// parseIntSimple parses a non-negative integer from a simple decimal
// string.
func parseIntSimple(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// tokenize converts raw YAML lines into parsed lines, skipping blanks
// and comments.
func tokenize(lines []string) []parsedLine {
	var result []parsedLine
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		indent := 0
		for _, c := range raw {
			if c == ' ' {
				indent++
			} else {
				break
			}
		}

		// Strip inline comments.
		content := trimmed
		if idx := findInlineComment(content); idx >= 0 {
			content = strings.TrimSpace(content[:idx])
		}

		seq := false
		if strings.HasPrefix(content, "- ") {
			seq = true
			content = strings.TrimPrefix(content, "- ")
			indent += 2 // logical indent past the "- "
		} else if content == "-" {
			seq = true
			content = ""
			indent += 2
		}

		key := ""
		value := ""
		if colonIdx := strings.Index(content, ": "); colonIdx >= 0 {
			key = content[:colonIdx]
			value = strings.TrimSpace(content[colonIdx+2:])
		} else if strings.HasSuffix(content, ":") {
			key = content[:len(content)-1]
		} else {
			// Plain scalar.
			value = content
		}

		// Strip quotes from values.
		value = stripQuotes(value)

		result = append(result, parsedLine{
			indent: indent,
			key:    key,
			value:  value,
			seq:    seq,
			lineNo: i + 1,
		})
	}
	return result
}

// findInlineComment finds the position of an inline comment that is not
// inside quotes.
func findInlineComment(s string) int {
	inSingle := false
	inDouble := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble && i > 0 && s[i-1] == ' ' {
				return i - 1
			}
		}
	}
	return -1
}

// stripQuotes removes surrounding single or double quotes from a
// string.
func stripQuotes(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') ||
			(s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// buildTree recursively builds a Node tree from tokenized lines
// between indices start and end, at the given parent indentation.
func buildTree(lines []parsedLine, start, end, parentIndent int) *Node {
	root := &Node{}
	if start < end {
		root.Line = lines[start].lineNo
	}

	i := start
	for i < end {
		pl := lines[i]
		if pl.indent <= parentIndent && !pl.seq {
			break
		}

		if pl.seq {
			// Sequence item. Find all continuation lines that
			// belong to this item: they are non-seq lines at the
			// same indent level or deeper.
			seqIndent := pl.indent
			subEnd := i + 1
			for subEnd < end {
				next := lines[subEnd]
				if next.seq && next.indent == seqIndent {
					// Another sequence item at the same level.
					break
				}
				actualIndent := next.indent
				if next.seq {
					actualIndent -= 2
				}
				if actualIndent < seqIndent {
					break
				}
				subEnd++
			}

			item := &Node{Line: pl.lineNo}
			if pl.key != "" {
				// First key-value on the "- " line itself.
				firstChild := &Node{Value: []byte(pl.value), Line: pl.lineNo}
				if pl.value == "" && subEnd > i+1 {
					firstChild = buildTree(lines, i+1, subEnd, seqIndent-1)
					firstChild.Line = pl.lineNo
				}
				item.Children = append(item.Children, &NamedNode{
					Key:  []byte(pl.key),
					Node: firstChild,
				})
				// Attach remaining sibling keys.
				for j := i + 1; j < subEnd; j++ {
					sib := lines[j]
					if sib.indent != seqIndent || sib.seq {
						continue
					}
					if sib.key == "" {
						continue
					}
					childNode := &Node{Value: []byte(sib.value), Line: sib.lineNo}
					if sib.value == "" {
						childEnd := findBlockEnd(lines, j+1, subEnd, sib.indent)
						if childEnd > j+1 {
							childNode = buildTree(lines, j+1, childEnd, sib.indent)
							childNode.Line = sib.lineNo
						}
					}
					item.Children = append(item.Children, &NamedNode{
						Key:  []byte(sib.key),
						Node: childNode,
					})
				}
			} else if pl.value != "" {
				item.Value = []byte(pl.value)
			} else {
				// Bare "- " followed by sub-keys.
				if subEnd > i+1 {
					item = buildTree(lines, i+1, subEnd, seqIndent-1)
					item.Line = pl.lineNo
				}
			}
			root.Items = append(root.Items, item)
			i = subEnd
			continue
		}

		if pl.key != "" {
			child := &Node{Value: []byte(pl.value), Line: pl.lineNo}
			subEnd := findBlockEnd(lines, i+1, end, pl.indent)
			if pl.value == "" && subEnd > i+1 {
				child = buildTree(lines, i+1, subEnd, pl.indent)
				child.Line = pl.lineNo
			}
			root.Children = append(root.Children, &NamedNode{
				Key:  []byte(pl.key),
				Node: child,
			})
			i = subEnd
		} else {
			i++
		}
	}
	return root
}

// findBlockEnd returns the index of the first line at or beyond start
// that has indentation <= parentIndent, marking the end of a block.
func findBlockEnd(lines []parsedLine, start, end, parentIndent int) int {
	for i := start; i < end; i++ {
		actualIndent := lines[i].indent
		if lines[i].seq {
			actualIndent -= 2
		}
		if actualIndent <= parentIndent {
			return i
		}
	}
	return end
}
