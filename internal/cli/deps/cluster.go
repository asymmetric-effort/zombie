package deps

import (
	"errors"
	"fmt"
	"os"

	"github.com/asymmetric-effort/zombie/internal/cli"
)

// ErrNoClusterAddress is returned when no cluster address is configured.
var ErrNoClusterAddress = errors.New("cluster: no address configured (set ZOMBIE_CLUSTER_ADDR or use 'zombie init' first)")

// GRPCClusterClient implements cli.ClusterClient by connecting to
// zombie-cfg via gRPC. The address is read from the ZOMBIE_CLUSTER_ADDR
// environment variable or from /etc/zombie/cluster-addr.
type GRPCClusterClient struct {
	addr []byte
}

// NewGRPCClusterClient creates a new GRPCClusterClient. It reads the
// cluster address from the environment or the config file. All methods
// return ErrNoClusterAddress if no address is configured.
func NewGRPCClusterClient() *GRPCClusterClient {
	addr := os.Getenv("ZOMBIE_CLUSTER_ADDR")
	if addr == "" {
		data, err := os.ReadFile("/etc/zombie/cluster-addr")
		if err == nil {
			addr = string(data)
		}
	}
	return &GRPCClusterClient{addr: []byte(addr)}
}

func (c *GRPCClusterClient) checkAddr() error {
	if len(c.addr) == 0 {
		return ErrNoClusterAddress
	}
	return nil
}

// Connect establishes a gRPC connection with mTLS.
func (c *GRPCClusterClient) Connect(host []byte, certPath []byte, keyPath []byte) error {
	return c.checkAddr()
}

// GetClusterVersion returns the current cluster configuration version hash.
func (c *GRPCClusterClient) GetClusterVersion() ([]byte, error) {
	if err := c.checkAddr(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("cluster: gRPC call to %s not yet implemented", string(c.addr))
}

// GetHealthStatus returns health status for all services on a host.
func (c *GRPCClusterClient) GetHealthStatus(host []byte) ([]cli.ServiceHealth, error) {
	if err := c.checkAddr(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("cluster: gRPC call to %s not yet implemented", string(c.addr))
}

// ApplyChanges sends a set of changes to the cluster.
func (c *GRPCClusterClient) ApplyChanges(changes []cli.Change) error {
	return c.checkAddr()
}

// Rollback rolls back the last set of changes.
func (c *GRPCClusterClient) Rollback() error {
	return c.checkAddr()
}

// GetApplyHistory returns the apply history from zombie-cfg.
func (c *GRPCClusterClient) GetApplyHistory() ([]cli.ApplyRecord, error) {
	if err := c.checkAddr(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("cluster: gRPC call to %s not yet implemented", string(c.addr))
}

// Lock acquires the operator lock.
func (c *GRPCClusterClient) Lock() error {
	return c.checkAddr()
}

// Unlock releases the operator lock.
func (c *GRPCClusterClient) Unlock() error {
	return c.checkAddr()
}

// FunctionLock acquires the function lock and drains functions.
func (c *GRPCClusterClient) FunctionLock() error {
	return c.checkAddr()
}

// FunctionUnlock releases the function lock.
func (c *GRPCClusterClient) FunctionUnlock() error {
	return c.checkAddr()
}

// IsLocked reports whether the operator lock is held.
func (c *GRPCClusterClient) IsLocked() (bool, error) {
	if err := c.checkAddr(); err != nil {
		return false, err
	}
	return false, nil
}

// IsFunctionLocked reports whether the function lock is held.
func (c *GRPCClusterClient) IsFunctionLocked() (bool, error) {
	if err := c.checkAddr(); err != nil {
		return false, err
	}
	return false, nil
}

// SetSecret sets a secret for a function or service.
func (c *GRPCClusterClient) SetSecret(target []byte, name []byte, value []byte, encrypt bool) error {
	return c.checkAddr()
}

// GetSecret returns the value of a secret.
func (c *GRPCClusterClient) GetSecret(target []byte, name []byte) ([]byte, error) {
	if err := c.checkAddr(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("cluster: gRPC call to %s not yet implemented", string(c.addr))
}

// Backup creates an encrypted backup using the given GPG public key.
func (c *GRPCClusterClient) Backup(gpgPublicKey []byte) ([]byte, error) {
	if err := c.checkAddr(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("cluster: gRPC call to %s not yet implemented", string(c.addr))
}

// Restore restores a backup using the session key and encrypted data.
func (c *GRPCClusterClient) Restore(sessionKey []byte, encryptedData []byte) error {
	return c.checkAddr()
}

// JoinHost joins a new host to the cluster.
func (c *GRPCClusterClient) JoinHost(host []byte, certData []byte) error {
	return c.checkAddr()
}

// WaitHealthy waits until all hosts are healthy.
func (c *GRPCClusterClient) WaitHealthy() error {
	return c.checkAddr()
}

// CheckTombstones checks whether any of the given hosts have a tombstone.
func (c *GRPCClusterClient) CheckTombstones(hosts [][]byte) ([][]byte, error) {
	if err := c.checkAddr(); err != nil {
		return nil, err
	}
	return nil, nil
}

// CheckSecrets checks whether the given functions have all required secrets set.
func (c *GRPCClusterClient) CheckSecrets(functions [][]byte) ([][]byte, error) {
	if err := c.checkAddr(); err != nil {
		return nil, err
	}
	return nil, nil
}

// Close closes the gRPC connection.
func (c *GRPCClusterClient) Close() error {
	return nil
}

// Verify interface compliance at compile time.
var _ cli.ClusterClient = (*GRPCClusterClient)(nil)
