package zombied

import (
	"errors"
	"testing"
)

// TestEgressControllerEnabled verifies an enabled controller.
func TestEgressControllerEnabled(t *testing.T) {
	ec := NewEgressController(true, nil)
	if !ec.IsEnabled() {
		t.Error("IsEnabled() = false, want true")
	}
}

// TestEgressControllerDisabled verifies a disabled controller.
func TestEgressControllerDisabled(t *testing.T) {
	ec := NewEgressController(false, nil)
	if ec.IsEnabled() {
		t.Error("IsEnabled() = true, want false")
	}
}

// TestEgressDisabledDeniesAll verifies disabled egress denies all connections.
func TestEgressDisabledDeniesAll(t *testing.T) {
	ec := NewEgressController(false, nil)
	err := ec.CheckConnection([]byte("1.2.3.4"), 443, []byte("tcp"))
	if !errors.Is(err, ErrEgressDisabled) {
		t.Errorf("CheckConnection() = %v, want ErrEgressDisabled", err)
	}
}

// TestEgressDisabledDeniesDNS verifies disabled egress denies DNS.
func TestEgressDisabledDeniesDNS(t *testing.T) {
	ec := NewEgressController(false, nil)
	err := ec.CheckDNS([]byte("example.com"))
	if !errors.Is(err, ErrEgressDisabled) {
		t.Errorf("CheckDNS() = %v, want ErrEgressDisabled", err)
	}
}

// TestEgressNoRulesDeniesAll verifies that no rules deny all connections.
func TestEgressNoRulesDeniesAll(t *testing.T) {
	ec := NewEgressController(true, nil)
	err := ec.CheckConnection([]byte("1.2.3.4"), 443, []byte("tcp"))
	if !errors.Is(err, ErrEgressDenied) {
		t.Errorf("CheckConnection() = %v, want ErrEgressDenied", err)
	}
}

// TestEgressWildcardDestination verifies wildcard destination allows all.
func TestEgressWildcardDestination(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("1.2.3.4"), 443, []byte("tcp")); err != nil {
		t.Errorf("CheckConnection(wildcard) = %v", err)
	}
}

// TestEgressExactIPMatch verifies exact IP address matching.
func TestEgressExactIPMatch(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("10.0.0.1"),
		Port:        443,
		Protocol:    []byte("tcp"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("10.0.0.1"), 443, []byte("tcp")); err != nil {
		t.Errorf("allowed IP = %v", err)
	}

	err := ec.CheckConnection([]byte("10.0.0.2"), 443, []byte("tcp"))
	if !errors.Is(err, ErrEgressDenied) {
		t.Errorf("denied IP = %v, want ErrEgressDenied", err)
	}
}

// TestEgressCIDRMatch verifies CIDR range matching.
func TestEgressCIDRMatch(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("10.0.0.0/8"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("10.1.2.3"), 80, []byte("tcp")); err != nil {
		t.Errorf("10.1.2.3 in 10.0.0.0/8 = %v", err)
	}

	err := ec.CheckConnection([]byte("192.168.1.1"), 80, []byte("tcp"))
	if !errors.Is(err, ErrEgressDenied) {
		t.Errorf("192.168.1.1 not in 10.0.0.0/8 = %v, want denied", err)
	}
}

// TestEgressHostnameMatch verifies exact hostname matching.
func TestEgressHostnameMatch(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("api.example.com"),
		Protocol:    []byte("tcp"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("api.example.com"), 443, []byte("tcp")); err != nil {
		t.Errorf("exact hostname = %v", err)
	}

	err := ec.CheckConnection([]byte("other.example.com"), 443, []byte("tcp"))
	if !errors.Is(err, ErrEgressDenied) {
		t.Errorf("different hostname = %v, want denied", err)
	}
}

// TestEgressWildcardHostname verifies wildcard hostname matching.
func TestEgressWildcardHostname(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*.example.com"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("api.example.com"), 443, []byte("tcp")); err != nil {
		t.Errorf("api.example.com matches *.example.com = %v", err)
	}

	if err := ec.CheckConnection([]byte("example.com"), 443, []byte("tcp")); err != nil {
		t.Errorf("example.com matches *.example.com = %v", err)
	}

	err := ec.CheckConnection([]byte("example.org"), 443, []byte("tcp"))
	if !errors.Is(err, ErrEgressDenied) {
		t.Errorf("example.org should not match *.example.com = %v", err)
	}
}

// TestEgressPortFilter verifies port filtering.
func TestEgressPortFilter(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Port:        443,
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("1.2.3.4"), 443, []byte("tcp")); err != nil {
		t.Errorf("port 443 = %v", err)
	}

	err := ec.CheckConnection([]byte("1.2.3.4"), 80, []byte("tcp"))
	if !errors.Is(err, ErrEgressDenied) {
		t.Errorf("port 80 = %v, want denied", err)
	}
}

// TestEgressProtocolFilter verifies protocol filtering.
func TestEgressProtocolFilter(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Protocol:    []byte("tcp"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("1.2.3.4"), 443, []byte("tcp")); err != nil {
		t.Errorf("tcp allowed = %v", err)
	}

	err := ec.CheckConnection([]byte("1.2.3.4"), 443, []byte("udp"))
	if !errors.Is(err, ErrEgressDenied) {
		t.Errorf("udp = %v, want denied", err)
	}
}

// TestEgressDNSAllowed verifies DNS lookup allowed by rules.
func TestEgressDNSAllowed(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("api.example.com"),
		Protocol:    []byte("tcp"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckDNS([]byte("api.example.com")); err != nil {
		t.Errorf("DNS allowed = %v", err)
	}
}

// TestEgressDNSDenied verifies DNS lookup denied by rules.
func TestEgressDNSDenied(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("api.example.com"),
		Protocol:    []byte("tcp"),
	}}
	ec := NewEgressController(true, rules)

	err := ec.CheckDNS([]byte("evil.example.org"))
	if !errors.Is(err, ErrDNSDenied) {
		t.Errorf("DNS denied = %v, want ErrDNSDenied", err)
	}
}

// TestEgressDNSWildcard verifies DNS lookup with wildcard rule.
func TestEgressDNSWildcard(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*.example.com"),
		Protocol:    []byte("tcp"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckDNS([]byte("sub.example.com")); err != nil {
		t.Errorf("DNS wildcard = %v", err)
	}
}

// TestEgressRules verifies Rules returns a copy.
func TestEgressRules(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	got := ec.Rules()
	if len(got) != 1 {
		t.Errorf("Rules() length = %d, want 1", len(got))
	}
}

// TestEgressMultipleRules verifies that any matching rule allows the connection.
func TestEgressMultipleRules(t *testing.T) {
	rules := []EgressRule{
		{Destination: []byte("10.0.0.0/8"), Port: 80, Protocol: []byte("tcp")},
		{Destination: []byte("api.example.com"), Port: 443, Protocol: []byte("tcp")},
	}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("10.1.2.3"), 80, []byte("tcp")); err != nil {
		t.Errorf("CIDR rule = %v", err)
	}
	if err := ec.CheckConnection([]byte("api.example.com"), 443, []byte("tcp")); err != nil {
		t.Errorf("hostname rule = %v", err)
	}

	err := ec.CheckConnection([]byte("api.example.com"), 80, []byte("tcp"))
	if !errors.Is(err, ErrEgressDenied) {
		t.Errorf("wrong port = %v, want denied", err)
	}
}

// TestValidateRuleValid verifies valid rules pass validation.
func TestValidateRuleValid(t *testing.T) {
	rules := []EgressRule{
		{Destination: []byte("*"), Protocol: []byte("tcp")},
		{Destination: []byte("10.0.0.0/8"), Protocol: []byte("udp")},
		{Destination: []byte("example.com"), Protocol: []byte("*")},
		{Destination: []byte("*.example.com"), Protocol: []byte("")},
	}
	for i, r := range rules {
		if err := ValidateRule(r); err != nil {
			t.Errorf("rule %d: %v", i, err)
		}
	}
}

// TestValidateRuleInvalid verifies invalid rules fail validation.
func TestValidateRuleInvalid(t *testing.T) {
	rules := []EgressRule{
		{Destination: nil, Protocol: []byte("tcp")},
		{Destination: []byte("*"), Protocol: []byte("icmp")},
	}
	for i, r := range rules {
		err := ValidateRule(r)
		if !errors.Is(err, ErrInvalidRule) {
			t.Errorf("rule %d: %v, want ErrInvalidRule", i, err)
		}
	}
}

// TestValidateRulesAll verifies batch validation.
func TestValidateRulesAll(t *testing.T) {
	good := []EgressRule{
		{Destination: []byte("*"), Protocol: []byte("tcp")},
		{Destination: []byte("10.0.0.0/8"), Protocol: []byte("*")},
	}
	if err := ValidateRules(good); err != nil {
		t.Errorf("ValidateRules(good) = %v", err)
	}

	bad := []EgressRule{
		{Destination: []byte("*"), Protocol: []byte("tcp")},
		{Destination: nil, Protocol: []byte("tcp")},
	}
	err := ValidateRules(bad)
	if !errors.Is(err, ErrInvalidRule) {
		t.Errorf("ValidateRules(bad) = %v, want ErrInvalidRule", err)
	}
}

// TestNoopTUNManager verifies the noop TUN manager.
func TestNoopTUNManager(t *testing.T) {
	tm := NewNoopTUNManager()
	if err := tm.CreateTUN(TUNConfig{Name: []byte("tun0"), ReplicaID: []byte("r1")}); err != nil {
		t.Errorf("CreateTUN() = %v", err)
	}
	if err := tm.DestroyTUN([]byte("r1")); err != nil {
		t.Errorf("DestroyTUN() = %v", err)
	}
}

// TestMatchProtocolCaseInsensitive verifies case-insensitive protocol matching.
func TestMatchProtocolCaseInsensitive(t *testing.T) {
	if !matchProtocol([]byte("TCP"), []byte("tcp")) {
		t.Error("TCP should match tcp")
	}
	if !matchProtocol([]byte("*"), []byte("udp")) {
		t.Error("* should match udp")
	}
}

// TestMatchDestinationCaseInsensitive verifies case-insensitive hostname matching.
func TestMatchDestinationCaseInsensitive(t *testing.T) {
	if !matchDestination([]byte("Example.COM"), []byte("example.com")) {
		t.Error("Example.COM should match example.com")
	}
}

// TestEgressCIDRHostnameNoMatch verifies CIDR does not match hostnames.
func TestEgressCIDRHostnameNoMatch(t *testing.T) {
	if matchDestination([]byte("10.0.0.0/8"), []byte("example.com")) {
		t.Error("CIDR should not match hostname")
	}
}

// TestEgressZeroPortMatchesAll verifies zero port matches any port.
func TestEgressZeroPortMatchesAll(t *testing.T) {
	rules := []EgressRule{{
		Destination: []byte("*"),
		Port:        0,
		Protocol:    []byte("*"),
	}}
	ec := NewEgressController(true, rules)

	if err := ec.CheckConnection([]byte("1.2.3.4"), 8080, []byte("tcp")); err != nil {
		t.Errorf("zero port = %v", err)
	}
}
