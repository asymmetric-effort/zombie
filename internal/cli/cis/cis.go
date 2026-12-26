// Package cis provides a real CIS Level 1 hardening implementation that
// applies security benchmarks to hosts via SSH.
package cis

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/asymmetric-effort/zombie/internal/cli"
)

// Errors returned by the CIS hardener.
var (
	// ErrHardenFailed is returned when hardening cannot be applied.
	ErrHardenFailed = errors.New("cis: hardening failed")

	// ErrVerifyFailed is returned when verification encounters an error.
	ErrVerifyFailed = errors.New("cis: verification failed")

	// ErrRepairFailed is returned when repair cannot fix drift.
	ErrRepairFailed = errors.New("cis: repair failed")
)

// disableServices is the list of services to disable for CIS Level 1.
var disableServices = [][]byte{
	[]byte("avahi-daemon"),
	[]byte("cups"),
	[]byte("rpcbind"),
	[]byte("nfs-server"),
	[]byte("vsftpd"),
	[]byte("xinetd"),
	[]byte("telnet.socket"),
}

// firewallRules is the list of iptables rules to apply.
var firewallRules = [][]byte{
	[]byte("iptables -P INPUT DROP"),
	[]byte("iptables -P FORWARD DROP"),
	[]byte("iptables -P OUTPUT ACCEPT"),
	[]byte("iptables -A INPUT -i lo -j ACCEPT"),
	[]byte("iptables -A INPUT -m state --state ESTABLISHED,RELATED -j ACCEPT"),
}

// passwordPolicyCmds is the list of commands for password policy.
var passwordPolicyCmds = [][]byte{
	[]byte("sed -i 's/^PASS_MAX_DAYS.*/PASS_MAX_DAYS 90/' /etc/login.defs"),
	[]byte("sed -i 's/^PASS_MIN_DAYS.*/PASS_MIN_DAYS 7/' /etc/login.defs"),
	[]byte("sed -i 's/^PASS_MIN_LEN.*/PASS_MIN_LEN 14/' /etc/login.defs"),
	[]byte("sed -i 's/^PASS_WARN_AGE.*/PASS_WARN_AGE 7/' /etc/login.defs"),
}

// auditCmds configures audit logging.
var auditCmds = [][]byte{
	[]byte("systemctl enable auditd"),
	[]byte("systemctl start auditd"),
}

// sysctlSettings is the list of kernel parameters for CIS Level 1.
var sysctlSettings = [][]byte{
	[]byte("sysctl -w net.ipv4.ip_forward=0"),
	[]byte("sysctl -w net.ipv4.conf.all.send_redirects=0"),
	[]byte("sysctl -w net.ipv4.conf.default.send_redirects=0"),
	[]byte("sysctl -w net.ipv4.conf.all.accept_source_route=0"),
	[]byte("sysctl -w net.ipv4.conf.all.accept_redirects=0"),
	[]byte("sysctl -w net.ipv4.conf.all.log_martians=1"),
	[]byte("sysctl -w net.ipv4.icmp_echo_ignore_broadcasts=1"),
}

// Hardener implements the cli.CISHardener interface.
type Hardener struct{}

// New creates a new CIS Hardener.
func New() *Hardener {
	return &Hardener{}
}

// Harden applies CIS Level 1 hardening to the host via SSH.
func (h *Hardener) Harden(ssh cli.SSHClient) error {
	for _, svc := range disableServices {
		cmd := append([]byte("systemctl disable --now "), svc...)
		_, _ = ssh.RunCommand(cmd)
	}

	for _, rule := range firewallRules {
		if _, err := ssh.RunCommand(rule); err != nil {
			return fmt.Errorf("%w: firewall rule %s: %v", ErrHardenFailed, rule, err)
		}
	}

	for _, cmd := range passwordPolicyCmds {
		if _, err := ssh.RunCommand(cmd); err != nil {
			return fmt.Errorf("%w: password policy: %v", ErrHardenFailed, err)
		}
	}

	for _, cmd := range auditCmds {
		if _, err := ssh.RunCommand(cmd); err != nil {
			return fmt.Errorf("%w: audit: %v", ErrHardenFailed, err)
		}
	}

	for _, cmd := range sysctlSettings {
		if _, err := ssh.RunCommand(cmd); err != nil {
			return fmt.Errorf("%w: sysctl: %v", ErrHardenFailed, err)
		}
	}

	return nil
}

// Verify checks whether CIS Level 1 hardening is in place.
func (h *Hardener) Verify(ssh cli.SSHClient) (bool, error) {
	for _, svc := range disableServices {
		cmd := append([]byte("systemctl is-active "), svc...)
		out, _ := ssh.RunCommand(cmd)
		if bytes.Contains(out, []byte("active")) && !bytes.Contains(out, []byte("inactive")) {
			return false, nil
		}
	}

	out, err := ssh.RunCommand([]byte("iptables -S"))
	if err != nil {
		return false, fmt.Errorf("%w: iptables: %v", ErrVerifyFailed, err)
	}
	if !bytes.Contains(out, []byte("-P INPUT DROP")) {
		return false, nil
	}
	if !bytes.Contains(out, []byte("-P FORWARD DROP")) {
		return false, nil
	}

	out, _ = ssh.RunCommand([]byte("systemctl is-active auditd"))
	trimmedAudit := bytes.TrimSpace(out)
	if !bytes.Equal(trimmedAudit, []byte("active")) {
		return false, nil
	}

	out, err = ssh.RunCommand([]byte("sysctl net.ipv4.ip_forward"))
	if err != nil {
		return false, fmt.Errorf("%w: sysctl: %v", ErrVerifyFailed, err)
	}
	if !bytes.Contains(out, []byte("= 0")) {
		return false, nil
	}

	return true, nil
}

// Repair fixes any CIS Level 1 drift by re-applying hardening.
func (h *Hardener) Repair(ssh cli.SSHClient) error {
	return h.Harden(ssh)
}
