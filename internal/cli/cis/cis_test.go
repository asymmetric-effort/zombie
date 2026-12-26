package cis

import (
	"errors"
	"testing"
)

type mockSSH struct {
	runCommands [][]byte
	runFunc     func(cmd []byte) ([]byte, error)
}

func (m *mockSSH) Connect(host []byte, user []byte, fingerprint []byte) error { return nil }
func (m *mockSSH) RunCommand(cmd []byte) ([]byte, error) {
	m.runCommands = append(m.runCommands, append([]byte(nil), cmd...))
	if m.runFunc != nil {
		return m.runFunc(cmd)
	}
	return nil, nil
}
func (m *mockSSH) Upload(localPath []byte, remotePath []byte) error { return nil }
func (m *mockSSH) Close() error                                     { return nil }

func TestNew(t *testing.T) {
	h := New()
	if h == nil {
		t.Fatal("New returned nil")
	}
}

func TestHardenSuccess(t *testing.T) {
	m := &mockSSH{}
	h := New()
	err := h.Harden(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(m.runCommands) == 0 {
		t.Error("no commands were run")
	}
}

func TestHardenFirewallError(t *testing.T) {
	callCount := 0
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			callCount++
			if callCount > len(disableServices) {
				return nil, errors.New("iptables failed")
			}
			return nil, nil
		},
	}
	h := New()
	err := h.Harden(m)
	if err == nil {
		t.Error("expected error for firewall failure")
	}
}

func TestHardenPasswordPolicyError(t *testing.T) {
	callCount := 0
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			callCount++
			threshold := len(disableServices) + len(firewallRules)
			if callCount > threshold {
				return nil, errors.New("sed failed")
			}
			return nil, nil
		},
	}
	h := New()
	err := h.Harden(m)
	if err == nil {
		t.Error("expected error for password policy failure")
	}
}

func TestHardenAuditError(t *testing.T) {
	callCount := 0
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			callCount++
			threshold := len(disableServices) + len(firewallRules) + len(passwordPolicyCmds)
			if callCount > threshold {
				return nil, errors.New("audit failed")
			}
			return nil, nil
		},
	}
	h := New()
	err := h.Harden(m)
	if err == nil {
		t.Error("expected error for audit failure")
	}
}

func TestHardenSysctlError(t *testing.T) {
	callCount := 0
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			callCount++
			threshold := len(disableServices) + len(firewallRules) + len(passwordPolicyCmds) + len(auditCmds)
			if callCount > threshold {
				return nil, errors.New("sysctl failed")
			}
			return nil, nil
		},
	}
	h := New()
	err := h.Harden(m)
	if err == nil {
		t.Error("expected error for sysctl failure")
	}
}

func TestVerifyAllPassing(t *testing.T) {
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			s := string(cmd)
			switch {
			case len(cmd) > 20 && string(cmd[:20]) == "systemctl is-active ":
				if s == "systemctl is-active auditd" {
					return []byte("active"), nil
				}
				return []byte("inactive"), nil
			case s == "iptables -S":
				return []byte("-P INPUT DROP\n-P FORWARD DROP\n-P OUTPUT ACCEPT\n"), nil
			case s == "sysctl net.ipv4.ip_forward":
				return []byte("net.ipv4.ip_forward = 0\n"), nil
			}
			return nil, nil
		},
	}
	h := New()
	ok, err := h.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected verify to pass")
	}
}

func TestVerifyServiceActive(t *testing.T) {
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			return []byte("active"), nil
		},
	}
	h := New()
	ok, err := h.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected verify to fail when service is active")
	}
}

func TestVerifyIptablesError(t *testing.T) {
	callCount := 0
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			callCount++
			if callCount <= len(disableServices) {
				return []byte("inactive"), nil
			}
			return nil, errors.New("iptables failed")
		},
	}
	h := New()
	_, err := h.Verify(m)
	if err == nil {
		t.Error("expected error for iptables failure")
	}
}

func TestVerifyIptablesInputNotDrop(t *testing.T) {
	callCount := 0
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			callCount++
			if callCount <= len(disableServices) {
				return []byte("inactive"), nil
			}
			return []byte("-P INPUT ACCEPT\n-P FORWARD DROP\n"), nil
		},
	}
	h := New()
	ok, err := h.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected verify to fail when INPUT is ACCEPT")
	}
}

func TestVerifyIptablesForwardNotDrop(t *testing.T) {
	callCount := 0
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			callCount++
			if callCount <= len(disableServices) {
				return []byte("inactive"), nil
			}
			return []byte("-P INPUT DROP\n-P FORWARD ACCEPT\n"), nil
		},
	}
	h := New()
	ok, err := h.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected verify to fail when FORWARD is ACCEPT")
	}
}

func TestVerifyAuditNotActive(t *testing.T) {
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			s := string(cmd)
			switch {
			case len(cmd) > 20 && string(cmd[:20]) == "systemctl is-active ":
				if s == "systemctl is-active auditd" {
					return []byte("inactive"), nil
				}
				return []byte("inactive"), nil
			case s == "iptables -S":
				return []byte("-P INPUT DROP\n-P FORWARD DROP\n"), nil
			}
			return nil, nil
		},
	}
	h := New()
	ok, err := h.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected verify to fail when auditd is inactive")
	}
}

func TestVerifySysctlError(t *testing.T) {
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			s := string(cmd)
			switch {
			case len(cmd) > 20 && string(cmd[:20]) == "systemctl is-active ":
				if s == "systemctl is-active auditd" {
					return []byte("active"), nil
				}
				return []byte("inactive"), nil
			case s == "iptables -S":
				return []byte("-P INPUT DROP\n-P FORWARD DROP\n"), nil
			case s == "sysctl net.ipv4.ip_forward":
				return nil, errors.New("sysctl failed")
			}
			return nil, nil
		},
	}
	h := New()
	_, err := h.Verify(m)
	if err == nil {
		t.Error("expected error for sysctl failure")
	}
}

func TestVerifySysctlNotZero(t *testing.T) {
	m := &mockSSH{
		runFunc: func(cmd []byte) ([]byte, error) {
			s := string(cmd)
			switch {
			case len(cmd) > 20 && string(cmd[:20]) == "systemctl is-active ":
				if s == "systemctl is-active auditd" {
					return []byte("active"), nil
				}
				return []byte("inactive"), nil
			case s == "iptables -S":
				return []byte("-P INPUT DROP\n-P FORWARD DROP\n"), nil
			case s == "sysctl net.ipv4.ip_forward":
				return []byte("net.ipv4.ip_forward = 1\n"), nil
			}
			return nil, nil
		},
	}
	h := New()
	ok, err := h.Verify(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected verify to fail when ip_forward=1")
	}
}

func TestRepairCallsHarden(t *testing.T) {
	m := &mockSSH{}
	h := New()
	err := h.Repair(m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(m.runCommands) == 0 {
		t.Error("repair should have run commands")
	}
}

func TestDisableServicesNotEmpty(t *testing.T) {
	if len(disableServices) == 0 {
		t.Error("disableServices is empty")
	}
}

func TestFirewallRulesNotEmpty(t *testing.T) {
	if len(firewallRules) == 0 {
		t.Error("firewallRules is empty")
	}
}

func TestPasswordPolicyCmdsNotEmpty(t *testing.T) {
	if len(passwordPolicyCmds) == 0 {
		t.Error("passwordPolicyCmds is empty")
	}
}

func TestAuditCmdsNotEmpty(t *testing.T) {
	if len(auditCmds) == 0 {
		t.Error("auditCmds is empty")
	}
}

func TestSysctlSettingsNotEmpty(t *testing.T) {
	if len(sysctlSettings) == 0 {
		t.Error("sysctlSettings is empty")
	}
}
