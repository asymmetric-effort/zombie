package deps

import (
	"fmt"
	"strings"

	"github.com/asymmetric-effort/zombie/internal/cli"
)

// SystemdAdapter implements cli.SystemdClient by running systemctl
// commands on the remote host via SSH.
type SystemdAdapter struct{}

// NewSystemdAdapter creates a new SystemdAdapter.
func NewSystemdAdapter() *SystemdAdapter {
	return &SystemdAdapter{}
}

// InstallUnit writes a systemd unit file on the remote host.
func (a *SystemdAdapter) InstallUnit(ssh cli.SSHClient, unit []byte) error {
	unitName := string(unit)
	unitContent := fmt.Sprintf(`[Unit]
Description=Zombie %s
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/%s start
Restart=on-failure
User=zombie
AmbientCapabilities=CAP_NET_BIND_SERVICE
Delegate=yes

[Install]
WantedBy=multi-user.target
`, unitName, unitName)

	cmd := fmt.Sprintf("sudo tee /etc/systemd/system/%s.service <<'UNIT'\n%sUNIT", unitName, unitContent)
	if _, err := ssh.RunCommand([]byte(cmd)); err != nil {
		return fmt.Errorf("systemd: install %s: %w", unitName, err)
	}
	if _, err := ssh.RunCommand([]byte("sudo systemctl daemon-reload")); err != nil {
		return fmt.Errorf("systemd: daemon-reload: %w", err)
	}
	return nil
}

// StartUnit starts a systemd unit on the remote host.
func (a *SystemdAdapter) StartUnit(ssh cli.SSHClient, unit []byte) error {
	_, err := ssh.RunCommand([]byte("sudo systemctl start " + string(unit)))
	return err
}

// StopUnit stops a systemd unit on the remote host.
func (a *SystemdAdapter) StopUnit(ssh cli.SSHClient, unit []byte) error {
	_, err := ssh.RunCommand([]byte("sudo systemctl stop " + string(unit)))
	return err
}

// EnableUnit enables a systemd unit on the remote host.
func (a *SystemdAdapter) EnableUnit(ssh cli.SSHClient, unit []byte) error {
	_, err := ssh.RunCommand([]byte("sudo systemctl enable " + string(unit)))
	return err
}

// IsActive checks whether a systemd unit is active on the remote host.
func (a *SystemdAdapter) IsActive(ssh cli.SSHClient, unit []byte) (bool, error) {
	out, err := ssh.RunCommand([]byte("sudo systemctl is-active " + string(unit)))
	if err != nil {
		return false, nil // systemctl is-active returns non-zero for inactive
	}
	return strings.TrimSpace(string(out)) == "active", nil
}

// Verify interface compliance at compile time.
var _ cli.SystemdClient = (*SystemdAdapter)(nil)
