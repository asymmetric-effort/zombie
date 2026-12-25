package yamlschema

import (
	"errors"
	"testing"
)

// TestParseEmpty verifies that empty input returns ErrEmpty.
func TestParseEmpty(t *testing.T) {
	_, err := Parse([]byte{})
	if !errors.Is(err, ErrEmpty) {
		t.Errorf("expected ErrEmpty, got %v", err)
	}
}

// TestParseNotUTF8 verifies that non-UTF-8 input returns ErrNotUTF8.
func TestParseNotUTF8(t *testing.T) {
	_, err := Parse([]byte{0xFF, 0xFE, 0x00, 0x01})
	if !errors.Is(err, ErrNotUTF8) {
		t.Errorf("expected ErrNotUTF8, got %v", err)
	}
}

// TestParseNoVersion verifies that missing version line returns ErrNoVersion.
func TestParseNoVersion(t *testing.T) {
	_, err := Parse([]byte("platform:\n  zombie_version: 1.0.0\n"))
	if !errors.Is(err, ErrNoVersion) {
		t.Errorf("expected ErrNoVersion, got %v", err)
	}
}

// TestParseVersionNotNumber verifies non-numeric version fails.
func TestParseVersionNotNumber(t *testing.T) {
	_, err := Parse([]byte("version: abc\n"))
	if !errors.Is(err, ErrNoVersion) {
		t.Errorf("expected ErrNoVersion, got %v", err)
	}
}

// TestParseUnknownVersion verifies unknown version fails.
func TestParseUnknownVersion(t *testing.T) {
	_, err := Parse([]byte("version: 99\n"))
	if !errors.Is(err, ErrUnknownVersion) {
		t.Errorf("expected ErrUnknownVersion, got %v", err)
	}
}

// TestParseValidVersion1 verifies version 1 is accepted.
func TestParseValidVersion1(t *testing.T) {
	root, err := Parse([]byte("version: 1\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if root == nil {
		t.Fatal("expected non-nil root")
	}
	v := root.GetValue("version")
	if v != "1" {
		t.Errorf("version = %q, want %q", v, "1")
	}
}

// TestParseWithComments verifies that comments are skipped.
func TestParseWithComments(t *testing.T) {
	input := "# This is a comment\nversion: 1\n# Another comment\nplatform:\n  zombie_version: 1.0.0\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if root.Get("platform") == nil {
		t.Error("expected platform key")
	}
}

// TestParseNestedMapping verifies nested mappings are parsed.
func TestParseNestedMapping(t *testing.T) {
	input := "version: 1\nplatform:\n  zombie_version: 1.0.0\n  hosts:\n    - ip: 192.0.2.11\n      ssh_user: zombie\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	platform := root.Get("platform")
	if platform == nil {
		t.Fatal("missing platform")
	}
	zv := platform.GetValue("zombie_version")
	if zv != "1.0.0" {
		t.Errorf("zombie_version = %q, want %q", zv, "1.0.0")
	}
	hosts := platform.Get("hosts")
	if hosts == nil {
		t.Fatal("missing hosts")
	}
	if len(hosts.Items) != 1 {
		t.Fatalf("expected 1 host, got %d", len(hosts.Items))
	}
	ip := hosts.Items[0].GetValue("ip")
	if ip != "192.0.2.11" {
		t.Errorf("ip = %q, want %q", ip, "192.0.2.11")
	}
}

// TestParseSequenceScalars verifies parsing sequences of scalars.
func TestParseSequenceScalars(t *testing.T) {
	input := "version: 1\nsecrets:\n  - mailApiKey\n  - dbPassword\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	secrets := root.Get("secrets")
	if secrets == nil {
		t.Fatal("missing secrets")
	}
	if len(secrets.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(secrets.Items))
	}
	if string(secrets.Items[0].Value) != "mailApiKey" {
		t.Errorf("item[0] = %q", string(secrets.Items[0].Value))
	}
	if string(secrets.Items[1].Value) != "dbPassword" {
		t.Errorf("item[1] = %q", string(secrets.Items[1].Value))
	}
}

// TestParseInlineComment verifies inline comments are stripped.
func TestParseInlineComment(t *testing.T) {
	input := "version: 1 # schema version\nname: test # a name\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	name := root.GetValue("name")
	if name != "test" {
		t.Errorf("name = %q, want %q", name, "test")
	}
}

// TestParseQuotedValues verifies quotes are stripped.
func TestParseQuotedValues(t *testing.T) {
	input := "version: 1\nsingle: 'hello'\ndouble: \"world\"\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if root.GetValue("single") != "hello" {
		t.Errorf("single = %q", root.GetValue("single"))
	}
	if root.GetValue("double") != "world" {
		t.Errorf("double = %q", root.GetValue("double"))
	}
}

// TestParseBlankLines verifies blank lines are skipped.
func TestParseBlankLines(t *testing.T) {
	input := "\n\n\nversion: 1\n\nname: test\n\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if root.GetValue("name") != "test" {
		t.Errorf("name = %q", root.GetValue("name"))
	}
}

// TestParseAllComments verifies that all-comment input returns ErrNoVersion.
func TestParseAllComments(t *testing.T) {
	_, err := Parse([]byte("# just comments\n# nothing else\n"))
	if !errors.Is(err, ErrNoVersion) {
		t.Errorf("expected ErrNoVersion, got %v", err)
	}
}

// TestNodeGetNil verifies Get on nil node returns nil.
func TestNodeGetNil(t *testing.T) {
	var n *Node
	if n.Get("key") != nil {
		t.Error("expected nil")
	}
}

// TestNodeGetValueMissing verifies GetValue for missing key.
func TestNodeGetValueMissing(t *testing.T) {
	n := &Node{}
	if n.GetValue("missing") != "" {
		t.Error("expected empty string")
	}
}

// TestNodeIsScalar verifies IsScalar.
func TestNodeIsScalar(t *testing.T) {
	scalar := &Node{Value: []byte("hello")}
	if !scalar.IsScalar() {
		t.Error("expected scalar")
	}
	mapping := &Node{Children: []*NamedNode{{Key: []byte("k"), Node: &Node{}}}}
	if mapping.IsScalar() {
		t.Error("mapping should not be scalar")
	}
	seq := &Node{Items: []*Node{{Value: []byte("a")}}}
	if seq.IsScalar() {
		t.Error("sequence should not be scalar")
	}
	var nilNode *Node
	if nilNode.IsScalar() {
		t.Error("nil should not be scalar")
	}
}

// TestParseIntSimple verifies the integer parser.
func TestParseIntSimple(t *testing.T) {
	tests := []struct {
		input string
		want  int
		ok    bool
	}{
		{"0", 0, true}, {"1", 1, true}, {"42", 42, true},
		{"999", 999, true}, {"", 0, false}, {"abc", 0, false},
		{"1a", 0, false}, {"-1", 0, false},
	}
	for _, tc := range tests {
		got, ok := parseIntSimple(tc.input)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseIntSimple(%q) = (%d, %v), want (%d, %v)", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}

// TestStripQuotes verifies quote stripping.
func TestStripQuotes(t *testing.T) {
	tests := []struct{ input, want string }{
		{`"hello"`, "hello"}, {`'hello'`, "hello"}, {`hello`, "hello"},
		{`""`, ""}, {`"`, `"`}, {`a`, `a`}, {``, ``},
	}
	for _, tc := range tests {
		got := stripQuotes(tc.input)
		if got != tc.want {
			t.Errorf("stripQuotes(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

// TestFindInlineComment verifies inline comment detection.
func TestFindInlineComment(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"value # comment", 5}, {"value", -1},
		{`"value # not comment"`, -1}, {`'value # not comment'`, -1},
		{"# full line comment", -1}, {"a #b", 1},
	}
	for _, tc := range tests {
		got := findInlineComment(tc.input)
		if got != tc.want {
			t.Errorf("findInlineComment(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

// TestParseComplexYAML verifies parsing a full zombie.yaml.
func TestParseComplexYAML(t *testing.T) {
	input := "version: 1\n\nplatform:\n  zombie_version: 1.0.0\n  hosts:\n    - ip: 192.0.2.11\n      ssh_user: zombie\n    - ip: 192.0.2.12\n      ssh_user: zombie\n      available: false\n  services:\n    zombied:\n      drain_timeout: 10m\n      max_runtime: 3600\n\nfunctions:\n  - name: createOrder\n    source: ./functions/create-order\n    entry_point: CreateOrder\n    resources:\n      memory: 128MiB\n      cpu: 0.5\n      max_replicas: 50\n    ingress:\n      external:\n        - protocol: https\n          bind: orders.example.com\n          rate_limit: 100\n    egress:\n      endpoints:\n        - sendReceipt\n"

	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	functions := root.Get("functions")
	if functions == nil {
		t.Fatal("missing functions")
	}
	if len(functions.Items) != 1 {
		t.Fatalf("expected 1 function, got %d", len(functions.Items))
	}
	fn := functions.Items[0]
	if fn.GetValue("name") != "createOrder" {
		t.Errorf("name = %q", fn.GetValue("name"))
	}
	if fn.GetValue("entry_point") != "CreateOrder" {
		t.Errorf("entry_point = %q", fn.GetValue("entry_point"))
	}
	res := fn.Get("resources")
	if res == nil {
		t.Fatal("missing resources")
	}
	if res.GetValue("memory") != "128MiB" {
		t.Errorf("memory = %q", res.GetValue("memory"))
	}
}

// TestParseVersionWithLeadingComments verifies leading comments.
func TestParseVersionWithLeadingComments(t *testing.T) {
	input := "# file header\n# more comments\nversion: 1\nname: test\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if root.GetValue("version") != "1" {
		t.Errorf("version = %q", root.GetValue("version"))
	}
}

// TestParseBareSequenceItem verifies a bare "- " with sub-keys.
func TestParseBareSequenceItem(t *testing.T) {
	input := "version: 1\nitems:\n  -\n    key: value\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	items := root.Get("items")
	if items == nil || len(items.Items) == 0 {
		t.Fatal("expected items")
	}
}

// TestParseVersionColonNoSpace verifies "version:" with no value.
func TestParseVersionColonNoSpace(t *testing.T) {
	_, err := Parse([]byte("version:\n"))
	if !errors.Is(err, ErrNoVersion) {
		t.Errorf("expected ErrNoVersion, got %v", err)
	}
}

// TestKnownVersions verifies that version 1 is in the list.
func TestKnownVersions(t *testing.T) {
	found := false
	for _, v := range KnownVersions {
		if v == 1 {
			found = true
		}
	}
	if !found {
		t.Error("version 1 not in KnownVersions")
	}
}

// TestParseSequenceWithMappings verifies sequences of mappings.
func TestParseSequenceWithMappings(t *testing.T) {
	input := "version: 1\nhosts:\n  - ip: 10.0.0.1\n    user: admin\n  - ip: 10.0.0.2\n    user: root\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hosts := root.Get("hosts")
	if hosts == nil {
		t.Fatal("missing hosts")
	}
	if len(hosts.Items) != 2 {
		t.Fatalf("expected 2 hosts, got %d", len(hosts.Items))
	}
	if hosts.Items[0].GetValue("ip") != "10.0.0.1" {
		t.Errorf("host[0].ip = %q", hosts.Items[0].GetValue("ip"))
	}
	if hosts.Items[1].GetValue("user") != "root" {
		t.Errorf("host[1].user = %q", hosts.Items[1].GetValue("user"))
	}
}

// TestParseDeepNesting verifies deeply nested structures.
func TestParseDeepNesting(t *testing.T) {
	input := "version: 1\na:\n  b:\n    c:\n      d: value\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	a := root.Get("a")
	if a == nil {
		t.Fatal("missing a")
	}
	b := a.Get("b")
	if b == nil {
		t.Fatal("missing b")
	}
	c := b.Get("c")
	if c == nil {
		t.Fatal("missing c")
	}
	if c.GetValue("d") != "value" {
		t.Errorf("d = %q", c.GetValue("d"))
	}
}

// TestParseSequenceKeyWithSubkeys verifies sequence item with key
// that has children.
func TestParseSequenceKeyWithSubkeys(t *testing.T) {
	input := "version: 1\nitems:\n  - name: test\n    sub:\n      key: val\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	items := root.Get("items")
	if items == nil || len(items.Items) != 1 {
		t.Fatal("expected 1 item")
	}
	sub := items.Items[0].Get("sub")
	if sub == nil {
		t.Fatal("missing sub")
	}
	if sub.GetValue("key") != "val" {
		t.Errorf("sub.key = %q", sub.GetValue("key"))
	}
}

// TestParseSequenceKeyWithEmptyValueSubkeys verifies sequence item
// "- key:" with sub-keys.
func TestParseSequenceKeyWithEmptyValueSubkeys(t *testing.T) {
	input := "version: 1\nitems:\n  - parent:\n      child: val\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	items := root.Get("items")
	if items == nil || len(items.Items) != 1 {
		t.Fatal("expected 1 item")
	}
	parent := items.Items[0].Get("parent")
	if parent == nil {
		t.Fatal("missing parent")
	}
	if parent.GetValue("child") != "val" {
		t.Errorf("child = %q", parent.GetValue("child"))
	}
}

// TestParseNestedSequences verifies nested sequence items termination.
func TestParseNestedSequences(t *testing.T) {
	input := "version: 1\nouter:\n  - inner:\n      - a\n      - b\n  - other: val\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	outer := root.Get("outer")
	if outer == nil {
		t.Fatal("missing outer")
	}
	if len(outer.Items) != 2 {
		t.Fatalf("expected 2 outer items, got %d", len(outer.Items))
	}
}

// TestParseSequenceWithScalarSiblings verifies sequence items followed
// by scalar siblings at same indent cause break.
func TestParseSequenceWithScalarSiblings(t *testing.T) {
	input := "version: 1\na:\n  - x\nb: val\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	a := root.Get("a")
	if a == nil || len(a.Items) != 1 {
		t.Fatal("expected 1 item in a")
	}
	if root.GetValue("b") != "val" {
		t.Errorf("b = %q", root.GetValue("b"))
	}
}

// TestBuildTreeSeqKeyNoChildren verifies a seq item key with no
// sub-keys but no value.
func TestBuildTreeSeqKeyNoChildren(t *testing.T) {
	input := "version: 1\nlist:\n  - name:\n"
	root, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	list := root.Get("list")
	if list == nil || len(list.Items) != 1 {
		t.Fatal("expected 1 item")
	}
}
