package yamlschema

import (
	"strings"
	"testing"
)

// TestValidateNetworkNil verifies nil functions section.
func TestValidateNetworkNil(t *testing.T) {
	failures := ValidateNetwork(&Node{})
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestValidateNetworkNoDuplicates verifies clean config passes.
func TestValidateNetworkNoDuplicates(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "https", bind: "foo.example.com"}}},
		{name: "bar", rules: []testRule{{protocol: "https", bind: "bar.example.com"}}},
	}, "letsencrypt")
	failures := ValidateNetwork(root)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failureMessages(failures))
	}
}

// TestValidateNetworkDuplicateFQDN verifies duplicate FQDN/protocol detection.
func TestValidateNetworkDuplicateFQDN(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "https", bind: "orders.example.com"}}},
		{name: "bar", rules: []testRule{{protocol: "https", bind: "orders.example.com"}}},
	}, "letsencrypt")
	failures := ValidateNetwork(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "duplicate bind") {
			found = true
		}
	}
	if !found {
		t.Error("expected duplicate bind failure")
	}
}

// TestValidateNetworkDifferentProtocol verifies different protocols allowed.
func TestValidateNetworkDifferentProtocol(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{
			{protocol: "https", bind: "orders.example.com"},
			{protocol: "grpc", bind: "orders.example.com"},
		}},
	}, "letsencrypt")
	failures := ValidateNetwork(root)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestValidateNetworkPortConflict verifies TCP port conflict detection.
func TestValidateNetworkPortConflict(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "tcp", bind: "192.0.2.11", port: "8080"}}},
		{name: "bar", rules: []testRule{{protocol: "tcp", bind: "192.0.2.11", port: "8080"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "port conflict") {
			found = true
		}
	}
	if !found {
		t.Error("expected port conflict failure")
	}
}

// TestValidateNetworkWildcardConflict verifies 0.0.0.0 conflicts.
func TestValidateNetworkWildcardConflict(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "tcp", bind: "192.0.2.11", port: "9090"}}},
		{name: "bar", rules: []testRule{{protocol: "tcp", bind: "0.0.0.0", port: "9090"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "0.0.0.0") {
			found = true
		}
	}
	if !found {
		t.Error("expected 0.0.0.0 conflict failure")
	}
}

// TestValidateNetworkWildcardFirst verifies 0.0.0.0 registered first conflicts.
func TestValidateNetworkWildcardFirst(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "tcp", bind: "0.0.0.0", port: "9090"}}},
		{name: "bar", rules: []testRule{{protocol: "tcp", bind: "192.0.2.11", port: "9090"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "conflict") {
			found = true
		}
	}
	if !found {
		t.Error("expected conflict failure")
	}
}

// TestValidateNetworkIPBindWithManualTLS verifies IP bind with manual TLS.
func TestValidateNetworkIPBindWithManualTLS(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "https", bind: "192.0.2.11"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestValidateNetworkIPBindWithNonManualTLS verifies IP bind without manual TLS fails.
func TestValidateNetworkIPBindWithNonManualTLS(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "https", bind: "192.0.2.11"}}},
	}, "letsencrypt")
	failures := ValidateNetwork(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "manual") {
			found = true
		}
	}
	if !found {
		t.Error("expected manual TLS failure")
	}
}

// TestValidateNetworkGrpcIPBindNonManual verifies gRPC IP bind without manual TLS.
func TestValidateNetworkGrpcIPBindNonManual(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "grpc", bind: "10.0.0.1"}}},
	}, "cloudflare")
	failures := ValidateNetwork(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "manual") {
			found = true
		}
	}
	if !found {
		t.Error("expected manual TLS failure for gRPC")
	}
}

// TestValidateNetworkDisabledIngress verifies disabled ingress is skipped.
func TestValidateNetworkDisabledIngress(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("name"), Node: &Node{Value: []byte("scheduler")}},
				{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
			}},
		}}},
	}}
	failures := ValidateNetwork(root)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestValidateNetworkNoExternal verifies ingress without external.
func TestValidateNetworkNoExternal(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("name"), Node: &Node{Value: []byte("internal")}},
				{Key: []byte("ingress"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("endpoints"), Node: &Node{Items: []*Node{{Value: []byte("otherFunc")}}}},
				}}},
			}},
		}}},
	}}
	failures := ValidateNetwork(root)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestIsIPAddress verifies IP address detection.
func TestIsIPAddress(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"192.0.2.11", true}, {"0.0.0.0", true}, {"10.0.0.1", true},
		{"255.255.255.255", true}, {"orders.example.com", false},
		{"localhost", false}, {"", false}, {"::1", true},
		{"192.168.1", false}, {"1.2.3.4.5", false}, {"1.2.3.abc", false}, {"1.2.3.", false},
	}
	for _, tc := range tests {
		got := isIPAddress(tc.input)
		if got != tc.want {
			t.Errorf("isIPAddress(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

// TestGetTLSMethod verifies TLS method extraction.
func TestGetTLSMethod(t *testing.T) {
	root := buildNetworkTestRoot(nil, "cloudflare")
	if getTLSMethod(root) != "cloudflare" {
		t.Errorf("method = %q", getTLSMethod(root))
	}
}

// TestGetTLSMethodMissing verifies empty when not set.
func TestGetTLSMethodMissing(t *testing.T) {
	if getTLSMethod(&Node{}) != "" {
		t.Error("expected empty")
	}
}

// TestGetTLSMethodNoPlatform verifies no panic.
func TestGetTLSMethodNoPlatform(t *testing.T) {
	if getTLSMethod(&Node{Children: []*NamedNode{}}) != "" {
		t.Error("expected empty")
	}
}

// TestGetTLSMethodNoServices verifies no panic.
func TestGetTLSMethodNoServices(t *testing.T) {
	root := &Node{Children: []*NamedNode{{Key: []byte("platform"), Node: &Node{}}}}
	if getTLSMethod(root) != "" {
		t.Error("expected empty")
	}
}

// TestGetTLSMethodNoEdge verifies no panic.
func TestGetTLSMethodNoEdge(t *testing.T) {
	root := &Node{Children: []*NamedNode{{Key: []byte("platform"), Node: &Node{
		Children: []*NamedNode{{Key: []byte("services"), Node: &Node{}}},
	}}}}
	if getTLSMethod(root) != "" {
		t.Error("expected empty")
	}
}

// TestGetTLSMethodNoTLS verifies no panic.
func TestGetTLSMethodNoTLS(t *testing.T) {
	root := &Node{Children: []*NamedNode{{Key: []byte("platform"), Node: &Node{
		Children: []*NamedNode{{Key: []byte("services"), Node: &Node{
			Children: []*NamedNode{{Key: []byte("zombie-edge"), Node: &Node{}}},
		}}},
	}}}}
	if getTLSMethod(root) != "" {
		t.Error("expected empty")
	}
}

// TestValidateNetworkEmptyBindOrProtocol verifies empty fields skipped.
func TestValidateNetworkEmptyBindOrProtocol(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("name"), Node: &Node{Value: []byte("test")}},
				{Key: []byte("ingress"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("external"), Node: &Node{Items: []*Node{
						{Children: []*NamedNode{
							{Key: []byte("protocol"), Node: &Node{Value: []byte("")}},
							{Key: []byte("bind"), Node: &Node{Value: []byte("test.com")}},
						}},
					}}},
				}}},
			}},
		}}},
	}}
	failures := ValidateNetwork(root)
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestValidateNetworkUDPPortConflict verifies UDP port conflicts.
func TestValidateNetworkUDPPortConflict(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "udp", bind: "192.0.2.11", port: "5000"}}},
		{name: "bar", rules: []testRule{{protocol: "udp", bind: "192.0.2.11", port: "5000"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "port conflict") {
			found = true
		}
	}
	if !found {
		t.Error("expected port conflict failure for UDP")
	}
}

// TestValidateNetworkNoIngress verifies nil ingress skipped.
func TestValidateNetworkNoIngress(t *testing.T) {
	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("name"), Node: &Node{Value: []byte("test")}},
			}},
		}}},
	}}
	failures := ValidateNetwork(root)
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d", len(failures))
	}
}

type testRule struct {
	protocol    string
	bind        string
	port        string
	idleTimeout string
}

type testFunc struct {
	name  string
	rules []testRule
}

func buildNetworkTestRoot(funcs []testFunc, tlsMethod string) *Node {
	var fnItems []*Node
	for _, fn := range funcs {
		var ruleItems []*Node
		for _, r := range fn.rules {
			rule := &Node{Children: []*NamedNode{
				{Key: []byte("protocol"), Node: &Node{Value: []byte(r.protocol)}},
				{Key: []byte("bind"), Node: &Node{Value: []byte(r.bind)}},
			}}
			if r.port != "" {
				rule.Children = append(rule.Children, &NamedNode{Key: []byte("port"), Node: &Node{Value: []byte(r.port)}})
			}
			ruleItems = append(ruleItems, rule)
		}
		item := &Node{Children: []*NamedNode{
			{Key: []byte("name"), Node: &Node{Value: []byte(fn.name)}},
			{Key: []byte("ingress"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("external"), Node: &Node{Items: ruleItems}},
			}}},
		}}
		fnItems = append(fnItems, item)
	}
	return &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: fnItems}},
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("services"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("zombie-edge"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("tls"), Node: &Node{Children: []*NamedNode{
						{Key: []byte("method"), Node: &Node{Value: []byte(tlsMethod)}},
					}}},
				}}},
			}}},
		}}},
	}}
}

func buildNetworkTestRootWithTimeout(funcs []testFunc, tlsMethod string) *Node {
	var fnItems []*Node
	for _, fn := range funcs {
		var ruleItems []*Node
		for _, r := range fn.rules {
			rule := &Node{Children: []*NamedNode{
				{Key: []byte("protocol"), Node: &Node{Value: []byte(r.protocol)}},
				{Key: []byte("bind"), Node: &Node{Value: []byte(r.bind)}},
			}}
			if r.port != "" {
				rule.Children = append(rule.Children, &NamedNode{Key: []byte("port"), Node: &Node{Value: []byte(r.port)}})
			}
			if r.idleTimeout != "" {
				rule.Children = append(rule.Children, &NamedNode{Key: []byte("idle_timeout"), Node: &Node{Value: []byte(r.idleTimeout)}})
			}
			ruleItems = append(ruleItems, rule)
		}
		item := &Node{Children: []*NamedNode{
			{Key: []byte("name"), Node: &Node{Value: []byte(fn.name)}},
			{Key: []byte("ingress"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("external"), Node: &Node{Items: ruleItems}},
			}}},
		}}
		fnItems = append(fnItems, item)
	}
	return &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: fnItems}},
		{Key: []byte("platform"), Node: &Node{Children: []*NamedNode{
			{Key: []byte("services"), Node: &Node{Children: []*NamedNode{
				{Key: []byte("zombie-edge"), Node: &Node{Children: []*NamedNode{
					{Key: []byte("tls"), Node: &Node{Children: []*NamedNode{
						{Key: []byte("method"), Node: &Node{Value: []byte(tlsMethod)}},
					}}},
				}}},
			}}},
		}}},
	}}
}

// === Gap 5: UDP idle_timeout validation regression tests ===

func TestValidateNetworkUDPIdleTimeoutValid(t *testing.T) {
	root := buildNetworkTestRootWithTimeout([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "udp", bind: "192.0.2.11", port: "5000", idleTimeout: "30s"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	for _, f := range failures {
		if strings.Contains(f.Message, "idle_timeout") {
			t.Errorf("unexpected idle_timeout failure: %s", f.Message)
		}
	}
}

func TestValidateNetworkUDPIdleTimeoutInvalid(t *testing.T) {
	root := buildNetworkTestRootWithTimeout([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "udp", bind: "192.0.2.11", port: "5000", idleTimeout: "notaduration"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "idle_timeout") {
			found = true
		}
	}
	if !found {
		t.Error("expected invalid idle_timeout failure")
	}
}

func TestValidateNetworkUDPIdleTimeoutOptional(t *testing.T) {
	root := buildNetworkTestRoot([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "udp", bind: "192.0.2.11", port: "5000"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	for _, f := range failures {
		if strings.Contains(f.Message, "idle_timeout") {
			t.Errorf("unexpected idle_timeout failure: %s", f.Message)
		}
	}
}

func TestValidateNetworkTCPIdleTimeoutIgnored(t *testing.T) {
	root := buildNetworkTestRootWithTimeout([]testFunc{
		{name: "foo", rules: []testRule{{protocol: "tcp", bind: "192.0.2.11", port: "5000", idleTimeout: "notaduration"}}},
	}, "manual")
	failures := ValidateNetwork(root)
	for _, f := range failures {
		if strings.Contains(f.Message, "idle_timeout") {
			t.Errorf("unexpected idle_timeout failure for TCP: %s", f.Message)
		}
	}
}
