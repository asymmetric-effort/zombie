package yamlschema

import (
	"testing"
)

// TestBuildTreeNonSeqBreak exercises the break in buildTree when a non-sequence
// line has indent <= parentIndent, causing early termination.
func TestBuildTreeNonSeqBreak(t *testing.T) {
	// YAML where a child block ends and returns to parent indent.
	// The inner "b" key will cause the break in the for loop.
	input := `version: 1
a:
  x: 1
b: 2
`
	node, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}

	if len(node.Children) < 2 {
		t.Fatalf("expected at least 2 children, got %d", len(node.Children))
	}

	// "a" should have a child "x", and "b" should be a sibling.
	found := false
	for _, c := range node.Children {
		if string(c.Key) == "b" && string(c.Node.Value) == "2" {
			found = true
		}
	}
	if !found {
		t.Error("expected sibling key 'b' at root level")
	}
}

// TestBuildTreeNestedSeqInSeq exercises the actualIndent -= 2 branch when a
// nested sequence item appears inside a parent sequence item, triggering the
// sub-item boundary detection with seq=true.
func TestBuildTreeNestedSeqInSeq(t *testing.T) {
	// This YAML has a sequence item "- name: foo" followed by a nested
	// sequence "- subitem" at a deeper indent within the same parent sequence.
	// The continuation-line scan in buildTree must check next.seq to compute
	// actualIndent correctly.
	input := `version: 1
items:
  - name: foo
    - subitem
  - name: bar
`
	node, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}

	// Find the "items" key.
	var items *Node
	for _, c := range node.Children {
		if string(c.Key) == "items" {
			items = c.Node
			break
		}
	}
	if items == nil {
		t.Fatal("expected 'items' key")
	}
	if len(items.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items.Items))
	}
}

// TestBuildTreeSeqSiblingSkip exercises the sib.seq continue branch where
// a sequence item appears as a sibling within a "- key:" block.
// The sibling-keys loop checks if sib.seq is true and skips it.
func TestBuildTreeSeqSiblingSkip(t *testing.T) {
	// In this YAML, the "- name: foo" item has a nested sequence "- t1"
	// that appears as a sibling line. The sibling-keys loop should skip it
	// because sib.seq is true.
	input := `version: 1
entries:
  - name: foo
    - t1
    value: bar
`
	node, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}

	var entries *Node
	for _, c := range node.Children {
		if string(c.Key) == "entries" {
			entries = c.Node
			break
		}
	}
	if entries == nil {
		t.Fatal("expected 'entries' key")
	}
	if len(entries.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(entries.Items))
	}
}

// TestBuildTreeBareValueLine exercises the else branch (i++) in buildTree
// when encountering a line with no key in non-sequence context.
func TestBuildTreeBareValueLine(t *testing.T) {
	// A YAML document with a bare value line (no key, no dash) inside a block.
	// The parser should skip it.
	input := `version: 1
data:
  key1: val1
  bare_line_no_colon
  key2: val2
`
	node, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}

	var data *Node
	for _, c := range node.Children {
		if string(c.Key) == "data" {
			data = c.Node
			break
		}
	}
	if data == nil {
		t.Fatal("expected 'data' key")
	}
}
