package lint

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// checkMarkdown validates the correctness and the format of Markdown files.
func checkMarkdown(root string, files []string) []Failure {
	return checkEach(root, files, validateMarkdown, ".md")
}

// markdownFile has the state of the check of one file.
type markdownFile struct {
	root     string
	rel      string
	data     []byte
	code     map[int]bool
	level    int
	failures []Failure
}

// validateMarkdown checks the headings, code blocks, links and tabs of a file.
func validateMarkdown(root, rel string) []Failure {
	data, failures := readText(root, rel)
	if failures != nil {
		return failures
	}

	m := &markdownFile{root: root, rel: rel, data: data, code: map[int]bool{}}
	// The walk never returns an error, because visit never does.
	_ = ast.Walk(parseMarkdown(data), m.visit)

	for i, line := range bytes.Split(data, []byte("\n")) {
		if !m.code[i+1] && bytes.ContainsRune(line, '\t') {
			m.fail(i+1, "tab character found (use spaces)")
		}
	}
	return m.failures
}

// parseMarkdown returns the syntax tree of a Markdown file.
func parseMarkdown(data []byte) ast.Node {
	return goldmark.DefaultParser().Parse(text.NewReader(data))
}

// fail records a failure.
func (m *markdownFile) fail(line int, message string) {
	m.failures = append(m.failures, Failure{File: m.rel, Line: line, Message: message})
}

// visit checks one node of the syntax tree.
func (m *markdownFile) visit(node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	switch n := node.(type) {
	case *ast.Heading:
		if n.Level > m.level+1 {
			m.fail(lineAt(m.data, n.Pos()), fmt.Sprintf("heading of level %d after level %d", n.Level, m.level))
		}
		m.level = n.Level
	case *ast.CodeBlock:
		m.markCode(n.Lines())
	case *ast.FencedCodeBlock:
		m.markCode(n.Lines())
		m.checkFence(n)
	case *ast.Link:
		m.checkLink(lineAt(m.data, n.Pos()), n.Destination)
	case *ast.Image:
		m.checkLink(lineAt(m.data, n.Pos()), n.Destination)
	}
	return ast.WalkContinue, nil
}

// markCode records the lines of a code block, which can have tabs.
func (m *markdownFile) markCode(lines *text.Segments) {
	for i := range lines.Len() {
		m.code[lineAt(m.data, lines.At(i).Start)] = true
	}
}

// checkFence checks that a fenced code block has an end. The parser ends an
// open block at the end of the file.
func (m *markdownFile) checkFence(block *ast.FencedCodeBlock) {
	first := lineAt(m.data, block.Pos())
	last := first + block.Lines().Len() + 1
	lines := strings.Split(string(m.data), "\n")
	if last <= len(lines) {
		end := strings.TrimLeft(lines[last-1], " >")
		if strings.HasPrefix(end, "```") || strings.HasPrefix(end, "~~~") {
			return
		}
	}
	m.fail(first, "code block has no end")
}

// checkLink checks that the target of a link in the repository exists.
func (m *markdownFile) checkLink(line int, destination []byte) {
	target, err := url.Parse(string(destination))
	if err != nil {
		m.fail(line, "invalid link: "+err.Error())
		return
	}
	if target.Scheme != "" || target.Host != "" {
		return
	}

	path, data := m.rel, m.data
	if target.Path != "" {
		path = filepath.Join(filepath.Dir(m.rel), target.Path)
		if !filepath.IsLocal(path) {
			m.fail(line, "link leaves the repository: "+target.Path)
			return
		}
		if _, err := os.Stat(filepath.Join(m.root, path)); err != nil {
			m.fail(line, "broken link: "+target.Path)
			return
		}
	}
	if target.Fragment == "" || !hasExtension(path, ".md") {
		return
	}
	if path != m.rel {
		var failures []Failure
		if data, failures = readText(m.root, path); failures != nil {
			m.failures = append(m.failures, failures...)
			return
		}
	}
	if !markdownAnchors(data)[target.Fragment] {
		m.fail(line, "broken link: no heading #"+target.Fragment+" in "+path)
	}
}

// markdownAnchors returns the anchors that GitHub gives to the headings.
func markdownAnchors(data []byte) map[string]bool {
	anchors := map[string]bool{}
	_ = ast.Walk(parseMarkdown(data), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if heading, ok := node.(*ast.Heading); ok && entering {
			base := markdownAnchor(heading, data)
			anchor := base
			for i := 1; anchors[anchor]; i++ {
				anchor = fmt.Sprintf("%s-%d", base, i)
			}
			anchors[anchor] = true
		}
		return ast.WalkContinue, nil
	})
	return anchors
}

// markdownAnchor returns the anchor of a heading without a number: the text in
// lowercase, with hyphens for spaces and without punctuation.
func markdownAnchor(heading *ast.Heading, data []byte) string {
	var title strings.Builder
	_ = ast.Walk(heading, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if part, ok := node.(*ast.Text); ok && entering {
			title.Write(part.Value(data))
		}
		return ast.WalkContinue, nil
	})
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r):
			return unicode.ToLower(r)
		}
		return -1
	}, title.String())
}

func init() {
	registerChecker("markdown", checkMarkdown)
}
