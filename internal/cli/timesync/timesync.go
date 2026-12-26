// Package timesync provides a real time synchronization installer that
// detects the host OS and installs the appropriate NTP service.
package timesync

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/asymmetric-effort/zombie/internal/cli"
)

// OS family constants.
var (
	OSFamilyRHEL   = []byte("rhel")
	OSFamilyDebian = []byte("debian")
)

// Errors returned by the time sync installer.
var (
	// ErrUnknownOS is returned when the OS cannot be detected.
	ErrUnknownOS = errors.New("timesync: unknown OS family")

	// ErrInstallFailed is returned when installation fails.
	ErrInstallFailed = errors.New("timesync: installation failed")
)

// Installer implements the cli.TimeSyncInstaller interface.
type Installer struct{}

// New creates a new time sync Installer.
func New() *Installer {
	return &Installer{}
}

// DetectOS detects the host OS family by checking for /etc/redhat-release
// (RHEL/Rocky) or /etc/debian_version (Debian/Ubuntu).
func (ins *Installer) DetectOS(ssh cli.SSHClient) ([]byte, error) {
	out, err := ssh.RunCommand([]byte("test -f /etc/redhat-release && echo rhel || (test -f /etc/debian_version && echo debian || echo unknown)"))
	if err != nil {
		return nil, fmt.Errorf("timesync: detect OS: %w", err)
	}

	trimmed := bytes.TrimSpace(out)
	if bytes.Equal(trimmed, OSFamilyRHEL) {
		return OSFamilyRHEL, nil
	}
	if bytes.Equal(trimmed, OSFamilyDebian) {
		return OSFamilyDebian, nil
	}
	return nil, ErrUnknownOS
}

// Install installs and configures the appropriate time sync service.
func (ins *Installer) Install(ssh cli.SSHClient, osFamily []byte) error {
	if bytes.Equal(osFamily, OSFamilyRHEL) {
		return ins.installChronyd(ssh)
	}
	if bytes.Equal(osFamily, OSFamilyDebian) {
		return ins.installNTPD(ssh)
	}
	return ErrUnknownOS
}

func (ins *Installer) installChronyd(ssh cli.SSHClient) error {
	cmds := [][]byte{
		[]byte("dnf install -y chrony"),
		[]byte("systemctl enable chronyd"),
		[]byte("systemctl start chronyd"),
	}
	for _, cmd := range cmds {
		if _, err := ssh.RunCommand(cmd); err != nil {
			return fmt.Errorf("%w: %s: %v", ErrInstallFailed, cmd, err)
		}
	}
	return nil
}

func (ins *Installer) installNTPD(ssh cli.SSHClient) error {
	cmds := [][]byte{
		[]byte("apt-get update -y"),
		[]byte("apt-get install -y ntp"),
		[]byte("systemctl enable ntp"),
		[]byte("systemctl start ntp"),
	}
	for _, cmd := range cmds {
		if _, err := ssh.RunCommand(cmd); err != nil {
			return fmt.Errorf("%w: %s: %v", ErrInstallFailed, cmd, err)
		}
	}
	return nil
}

// Verify checks whether NTP is synchronized on the host.
func (ins *Installer) Verify(ssh cli.SSHClient) (bool, error) {
	out, err := ssh.RunCommand([]byte("timedatectl show --property=NTPSynchronized --value"))
	if err == nil {
		trimmed := bytes.TrimSpace(out)
		if bytes.Equal(trimmed, []byte("yes")) {
			return true, nil
		}
		return false, nil
	}

	out, err = ssh.RunCommand([]byte("chronyc tracking"))
	if err == nil && bytes.Contains(out, []byte("Leap status     : Normal")) {
		return true, nil
	}

	out, err = ssh.RunCommand([]byte("ntpq -p"))
	if err == nil && bytes.Contains(out, []byte("*")) {
		return true, nil
	}

	return false, nil
}
