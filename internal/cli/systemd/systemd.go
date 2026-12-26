// Package systemd provides a real systemd client implementation that
// invokes systemctl via os/exec without shell interpretation.
package systemd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

var (
	ErrEmptyUnit       = errors.New("systemd: empty unit name")
	ErrEmptyContent    = errors.New("systemd: empty unit content")
	ErrSystemctlFailed = errors.New("systemd: systemctl failed")
)

var unitDir = []byte("/etc/systemd/system")

// CommandRunner executes a command and returns combined output and error.
type CommandRunner func(name string, args ...string) ([]byte, error)

func defaultRunner(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %s", ErrSystemctlFailed, err, stderr.Bytes())
	}
	return out, nil
}

// Client implements the cli.SystemdClient interface.
type Client struct {
	runner CommandRunner
}

// New creates a new systemd Client.
func New() *Client { return &Client{runner: defaultRunner} }

// NewWithRunner creates a Client with a custom command runner.
func NewWithRunner(runner CommandRunner) *Client { return &Client{runner: runner} }

// InstallUnit writes a unit file and reloads the daemon.
func (c *Client) InstallUnit(name []byte, content []byte) error {
	if len(name) == 0 {
		return ErrEmptyUnit
	}
	if len(content) == 0 {
		return ErrEmptyContent
	}
	unitPath := filepath.Join(string(unitDir), string(name))
	if err := os.WriteFile(unitPath, content, 0o644); err != nil {
		return fmt.Errorf("systemd: write unit file: %w", err)
	}
	if _, err := c.runner("systemctl", "daemon-reload"); err != nil {
		return fmt.Errorf("systemd: daemon-reload: %w", err)
	}
	return nil
}

// StartUnit starts a systemd unit.
func (c *Client) StartUnit(name []byte) error {
	if len(name) == 0 {
		return ErrEmptyUnit
	}
	if _, err := c.runner("systemctl", "start", string(name)); err != nil {
		return fmt.Errorf("systemd: start %s: %w", name, err)
	}
	return nil
}

// StopUnit stops a systemd unit.
func (c *Client) StopUnit(name []byte) error {
	if len(name) == 0 {
		return ErrEmptyUnit
	}
	if _, err := c.runner("systemctl", "stop", string(name)); err != nil {
		return fmt.Errorf("systemd: stop %s: %w", name, err)
	}
	return nil
}

// RestartUnit restarts a systemd unit.
func (c *Client) RestartUnit(name []byte) error {
	if len(name) == 0 {
		return ErrEmptyUnit
	}
	if _, err := c.runner("systemctl", "restart", string(name)); err != nil {
		return fmt.Errorf("systemd: restart %s: %w", name, err)
	}
	return nil
}

// EnableUnit enables a systemd unit to start at boot.
func (c *Client) EnableUnit(name []byte) error {
	if len(name) == 0 {
		return ErrEmptyUnit
	}
	if _, err := c.runner("systemctl", "enable", string(name)); err != nil {
		return fmt.Errorf("systemd: enable %s: %w", name, err)
	}
	return nil
}

// IsActive checks whether a systemd unit is currently active.
func (c *Client) IsActive(name []byte) (bool, error) {
	if len(name) == 0 {
		return false, ErrEmptyUnit
	}
	out, err := c.runner("systemctl", "is-active", string(name))
	if err != nil {
		return false, nil
	}
	return bytes.HasPrefix(bytes.TrimSpace(out), []byte("active")), nil
}
