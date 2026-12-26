package deps

import (
	"github.com/asymmetric-effort/zombie/internal/cli"
	realsystemd "github.com/asymmetric-effort/zombie/internal/cli/systemd"
)

// SystemdAdapter wraps a real systemd.Client and implements
// cli.SystemdClient. The cli.SystemdClient interface passes an
// SSHClient parameter for remote operations; this adapter runs
// systemctl locally via the real systemd.Client and ignores the
// SSHClient parameter. For remote operations the CLI commands
// invoke SSH.RunCommand directly.
type SystemdAdapter struct {
	inner *realsystemd.Client
}

// NewSystemdAdapter creates a new SystemdAdapter.
func NewSystemdAdapter() *SystemdAdapter {
	return &SystemdAdapter{inner: realsystemd.New()}
}

// StartUnit starts a systemd unit locally.
func (a *SystemdAdapter) StartUnit(_ cli.SSHClient, unit []byte) error {
	return a.inner.StartUnit(unit)
}

// StopUnit stops a systemd unit locally.
func (a *SystemdAdapter) StopUnit(_ cli.SSHClient, unit []byte) error {
	return a.inner.StopUnit(unit)
}

// EnableUnit enables a systemd unit locally.
func (a *SystemdAdapter) EnableUnit(_ cli.SSHClient, unit []byte) error {
	return a.inner.EnableUnit(unit)
}

// IsActive checks whether a systemd unit is active locally.
func (a *SystemdAdapter) IsActive(_ cli.SSHClient, unit []byte) (bool, error) {
	return a.inner.IsActive(unit)
}

// Verify interface compliance at compile time.
var _ cli.SystemdClient = (*SystemdAdapter)(nil)
