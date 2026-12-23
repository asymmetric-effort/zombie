package zombied

import (
	"errors"
	"net"
	"strings"
	"sync"
)

// Protocol constants for egress rules.
const (
	ProtocolTCP = "tcp"
	ProtocolUDP = "udp"
	ProtocolAny = "*"
)

// Error values for egress networking.
var (
	// ErrEgressDenied indicates the egress rule check denied the connection.
	ErrEgressDenied = errors.New("egress: connection denied by rules")

	// ErrEgressDisabled indicates egress is disabled for this replica.
	ErrEgressDisabled = errors.New("egress: networking disabled")

	// ErrDNSDenied indicates a DNS lookup was denied by egress rules.
	ErrDNSDenied = errors.New("egress: DNS lookup denied")

	// ErrInvalidRule indicates a malformed egress rule.
	ErrInvalidRule = errors.New("egress: invalid rule")
)

// EgressRule defines an allowed egress destination.
type EgressRule struct {
	// Destination is the allowed destination. It can be:
	// - An IP address ("10.0.0.1")
	// - A CIDR range ("10.0.0.0/8")
	// - A hostname ("api.example.com")
	// - A wildcard ("*.example.com")
	// - "*" for any destination
	Destination []byte

	// Port is the allowed port. Zero means any port.
	Port uint16

	// Protocol is the allowed protocol: "tcp", "udp", or "*".
	Protocol []byte
}

// EgressController manages egress networking for a replica. Each replica
// has its own network namespace with a TUN device. zombied holds the
// other end and enforces egress rules.
type EgressController struct {
	mu       sync.RWMutex
	rules    []EgressRule
	enabled  bool
	dnsCache map[string][]net.IP
}

// NewEgressController creates an EgressController. If enabled is false,
// the replica has no virtual network interface and all egress is denied.
func NewEgressController(enabled bool, rules []EgressRule) *EgressController {
	return &EgressController{
		rules:    rules,
		enabled:  enabled,
		dnsCache: make(map[string][]net.IP),
	}
}

// IsEnabled reports whether egress networking is enabled.
func (ec *EgressController) IsEnabled() bool {
	ec.mu.RLock()
	defer ec.mu.RUnlock()
	return ec.enabled
}

// CheckConnection verifies that a connection to the given destination,
// port, and protocol is allowed by the egress rules.
func (ec *EgressController) CheckConnection(dest []byte, port uint16, protocol []byte) error {
	ec.mu.RLock()
	defer ec.mu.RUnlock()

	if !ec.enabled {
		return ErrEgressDisabled
	}

	for _, rule := range ec.rules {
		if matchRule(rule, dest, port, protocol) {
			return nil
		}
	}
	return ErrEgressDenied
}

// CheckDNS verifies that a DNS lookup for the given hostname is allowed
// by the egress rules. Only hostnames that match at least one egress
// rule destination are resolved.
func (ec *EgressController) CheckDNS(hostname []byte) error {
	ec.mu.RLock()
	defer ec.mu.RUnlock()

	if !ec.enabled {
		return ErrEgressDisabled
	}

	for _, rule := range ec.rules {
		if matchDestination(rule.Destination, hostname) {
			return nil
		}
	}
	return ErrDNSDenied
}

// Rules returns a copy of the current egress rules.
func (ec *EgressController) Rules() []EgressRule {
	ec.mu.RLock()
	defer ec.mu.RUnlock()
	out := make([]EgressRule, len(ec.rules))
	copy(out, ec.rules)
	return out
}

// matchRule checks whether a connection matches a single egress rule.
func matchRule(rule EgressRule, dest []byte, port uint16, protocol []byte) bool {
	// Check protocol.
	if !matchProtocol(rule.Protocol, protocol) {
		return false
	}

	// Check port.
	if rule.Port != 0 && rule.Port != port {
		return false
	}

	// Check destination.
	return matchDestination(rule.Destination, dest)
}

// matchProtocol checks whether the protocol matches.
func matchProtocol(ruleProto []byte, connProto []byte) bool {
	rp := strings.ToLower(string(ruleProto))
	cp := strings.ToLower(string(connProto))
	return rp == ProtocolAny || rp == cp
}

// matchDestination checks whether a destination matches a rule destination.
func matchDestination(ruleDest []byte, connDest []byte) bool {
	rd := string(ruleDest)
	cd := string(connDest)

	// Wildcard matches everything.
	if rd == "*" {
		return true
	}

	// CIDR range match.
	if _, cidr, err := net.ParseCIDR(rd); err == nil {
		ip := net.ParseIP(cd)
		if ip != nil {
			return cidr.Contains(ip)
		}
		// If connDest is a hostname, it does not match a CIDR rule.
		return false
	}

	// IP address exact match.
	ruleIP := net.ParseIP(rd)
	connIP := net.ParseIP(cd)
	if ruleIP != nil && connIP != nil {
		return ruleIP.Equal(connIP)
	}

	// Hostname wildcard match (e.g., "*.example.com").
	if len(rd) > 2 && rd[:2] == "*." {
		suffix := rd[1:] // ".example.com"
		if strings.HasSuffix(cd, suffix) {
			return true
		}
		// Also match the base domain itself.
		if cd == rd[2:] {
			return true
		}
		return false
	}

	// Exact hostname match (case-insensitive).
	return strings.EqualFold(rd, cd)
}

// ValidateRule checks that an EgressRule is well-formed.
func ValidateRule(rule EgressRule) error {
	if len(rule.Destination) == 0 {
		return ErrInvalidRule
	}

	proto := strings.ToLower(string(rule.Protocol))
	if proto != ProtocolTCP && proto != ProtocolUDP && proto != ProtocolAny && proto != "" {
		return ErrInvalidRule
	}

	return nil
}

// ValidateRules checks that all rules in a slice are well-formed.
func ValidateRules(rules []EgressRule) error {
	for _, rule := range rules {
		if err := ValidateRule(rule); err != nil {
			return err
		}
	}
	return nil
}

// TUNConfig holds configuration for a TUN device attached to a replica.
type TUNConfig struct {
	// Name is the name of the TUN device.
	Name []byte
	// ReplicaID identifies which replica owns this TUN.
	ReplicaID []byte
}

// TUNManager manages TUN devices for replica egress. In a real
// deployment, this creates actual TUN devices in the replica's network
// namespace. Here we define the interface for the user-space network
// stack interaction.
type TUNManager interface {
	// CreateTUN creates a TUN device for the given replica.
	CreateTUN(cfg TUNConfig) error
	// DestroyTUN destroys a TUN device for the given replica.
	DestroyTUN(replicaID []byte) error
}

// noopTUNManager is a no-op implementation of TUNManager for testing.
type noopTUNManager struct{}

// NewNoopTUNManager returns a TUNManager that does nothing.
func NewNoopTUNManager() TUNManager {
	return &noopTUNManager{}
}

func (n *noopTUNManager) CreateTUN(cfg TUNConfig) error     { return nil }
func (n *noopTUNManager) DestroyTUN(replicaID []byte) error { return nil }
