package deps

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/asymmetric-effort/zombie/internal/cli"
	realssh "github.com/asymmetric-effort/zombie/internal/cli/ssh"
)

// SSHAdapter wraps a real ssh.Client and implements cli.SSHClient.
// Connect reads the user's default SSH private key from ~/.ssh/id_ed25519
// (falling back to id_rsa). When a fingerprint is provided, host key
// verification uses ConnectWithFingerprint. Otherwise, the connection
// is rejected unless a HostKeyCallback is set.
type SSHAdapter struct {
	inner *realssh.Client
}

// NewSSHAdapter creates a new SSHAdapter with the default dial function.
func NewSSHAdapter() *SSHAdapter {
	return &SSHAdapter{inner: realssh.New(nil)}
}

// Connect establishes an SSH connection. It reads the user's default
// private key from disk and delegates to the real ssh.Client. When a
// fingerprint is provided, host key verification is performed against it.
func (a *SSHAdapter) Connect(host []byte, user []byte, fingerprint []byte) error {
	key, err := loadSSHKey()
	if err != nil {
		return fmt.Errorf("ssh: load key: %w", err)
	}
	if len(fingerprint) > 0 {
		return a.inner.ConnectWithFingerprint(host, user, key, fingerprint)
	}
	return a.inner.Connect(host, user, key)
}

// RunCommand delegates to the real ssh.Client.
func (a *SSHAdapter) RunCommand(cmd []byte) ([]byte, error) {
	return a.inner.RunCommand(cmd)
}

// Upload delegates to the real ssh.Client.
func (a *SSHAdapter) Upload(localPath []byte, remotePath []byte) error {
	return a.inner.Upload(localPath, remotePath)
}

// Close delegates to the real ssh.Client.
func (a *SSHAdapter) Close() error {
	return a.inner.Close()
}

// loadSSHKey reads the user's default SSH private key.
func loadSSHKey() ([]byte, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("ssh: user home dir: %w", err)
	}
	for _, name := range []string{"id_ed25519", "id_rsa"} {
		path := filepath.Join(home, ".ssh", name)
		data, err := os.ReadFile(path)
		if err == nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf("ssh: no private key found in ~/.ssh (tried id_ed25519, id_rsa)")
}

// Verify interface compliance at compile time.
var _ cli.SSHClient = (*SSHAdapter)(nil)
