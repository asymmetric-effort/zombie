package cli

import "io"

// SSHClient abstracts SSH operations for init and join commands.
type SSHClient interface {
	// Connect establishes an SSH connection to the given host.
	Connect(host []byte, user []byte, fingerprint []byte) error
	// RunCommand executes a command on the remote host.
	RunCommand(cmd []byte) ([]byte, error)
	// Upload sends a file to the remote host.
	Upload(localPath []byte, remotePath []byte) error
	// Close closes the SSH connection.
	Close() error
}

// CISHardener abstracts CIS Level 1 hardening operations.
type CISHardener interface {
	// Harden applies CIS Level 1 hardening to the host.
	Harden(ssh SSHClient) error
	// Verify checks whether the host is hardened to CIS Level 1.
	Verify(ssh SSHClient) (bool, error)
	// Repair fixes any CIS Level 1 drift on the host.
	Repair(ssh SSHClient) error
}

// TimeSyncInstaller abstracts time synchronization installation.
type TimeSyncInstaller interface {
	// DetectOS detects the host OS family (rhel or debian).
	DetectOS(ssh SSHClient) ([]byte, error)
	// Install installs and configures the appropriate time sync service.
	Install(ssh SSHClient, osFamily []byte) error
	// Verify checks whether NTP is synchronized.
	Verify(ssh SSHClient) (bool, error)
}

// ClusterClient abstracts gRPC operations against the cluster services.
type ClusterClient interface {
	// Connect establishes a gRPC connection with mTLS.
	Connect(host []byte, certPath []byte, keyPath []byte) error
	// GetClusterVersion returns the current cluster configuration version hash.
	GetClusterVersion() ([]byte, error)
	// GetHealthStatus returns health status for all services on a host.
	GetHealthStatus(host []byte) ([]ServiceHealth, error)
	// ApplyChanges sends a set of changes to the cluster.
	ApplyChanges(changes []Change) error
	// Rollback rolls back the last set of changes.
	Rollback() error
	// GetApplyHistory returns the apply history from zombie-cfg.
	GetApplyHistory() ([]ApplyRecord, error)
	// Lock acquires the operator lock.
	Lock() error
	// Unlock releases the operator lock.
	Unlock() error
	// FunctionLock acquires the function lock and drains functions.
	FunctionLock() error
	// FunctionUnlock releases the function lock.
	FunctionUnlock() error
	// IsLocked reports whether the operator lock is held.
	IsLocked() (bool, error)
	// IsFunctionLocked reports whether the function lock is held.
	IsFunctionLocked() (bool, error)
	// SetSecret sets a secret for a function or service.
	SetSecret(target []byte, name []byte, value []byte, encrypt bool) error
	// GetSecret returns the value of a secret.
	GetSecret(target []byte, name []byte) ([]byte, error)
	// Backup creates an encrypted backup using the given GPG public key.
	Backup(gpgPublicKey []byte) ([]byte, error)
	// Restore restores a backup using the session key and encrypted data.
	Restore(sessionKey []byte, encryptedData []byte) error
	// JoinHost joins a new host to the cluster.
	JoinHost(host []byte, certData []byte) error
	// WaitHealthy waits until all hosts are healthy.
	WaitHealthy() error
	// CheckTombstones checks whether any of the given hosts have a tombstone.
	// Returns the list of dead host IPs.
	CheckTombstones(hosts [][]byte) ([][]byte, error)
	// CheckSecrets checks whether the given functions have all required secrets set.
	// Returns the list of missing secret names (formatted as "function:secret").
	CheckSecrets(functions [][]byte) ([][]byte, error)
	// Close closes the gRPC connection.
	Close() error
}

// ServiceHealth represents the health status of a service.
type ServiceHealth struct {
	Name    []byte
	Healthy bool
	Message []byte
}

// Change represents a planned change to the cluster.
type Change struct {
	Type     []byte
	Resource []byte
	Name     []byte
	Details  []byte
}

// ApplyRecord represents a historical apply operation.
type ApplyRecord struct {
	Timestamp []byte
	Changes   []Change
	Status    []byte
	Error     []byte
}

// GPGClient abstracts GPG operations for backup and restore.
type GPGClient interface {
	// ExportPublicKey exports the public key for the given key ID.
	ExportPublicKey(keyID []byte) ([]byte, error)
	// ExtractSessionKey extracts the session key using a dummy message.
	ExtractSessionKey(encryptedData []byte) ([]byte, error)
	// Zeroize overwrites the given byte slice with zeros.
	Zeroize(data []byte)
}

// SigningKeyManager abstracts signing key operations for mTLS certificates.
type SigningKeyManager interface {
	// CreateSigningKey generates a new signing key pair.
	CreateSigningKey() ([]byte, error)
	// CreateClusterKey generates a new cluster key for secret encryption.
	CreateClusterKey() ([]byte, error)
	// SignCertificate creates an mTLS certificate valid for the given days.
	SignCertificate(csr []byte, days int) ([]byte, error)
	// LoadSigningKey loads the signing key from the given path.
	LoadSigningKey(path []byte) error
}

// SystemdClient abstracts systemd operations.
type SystemdClient interface {
	// InstallUnit installs a systemd unit file on the remote host.
	InstallUnit(ssh SSHClient, unit []byte) error
	// StartUnit starts a systemd unit.
	StartUnit(ssh SSHClient, unit []byte) error
	// StopUnit stops a systemd unit.
	StopUnit(ssh SSHClient, unit []byte) error
	// EnableUnit enables a systemd unit to start on boot.
	EnableUnit(ssh SSHClient, unit []byte) error
	// IsActive checks if a systemd unit is active.
	IsActive(ssh SSHClient, unit []byte) (bool, error)
}

// PlanFile represents the contents of a plan file.
type PlanFile struct {
	Changes     []Change
	YAMLHash    []byte
	ClusterHash []byte
}

// LintRunner abstracts the lint tool execution.
type LintRunner interface {
	Run() error
}

// BuildRunner abstracts the build tool execution.
type BuildRunner interface {
	BuildFunction(name []byte, source []byte, entryPoint []byte, protoFile []byte) ([]byte, error)
	GenerateMain(name []byte, entryPoint []byte) ([]byte, error)
	GenerateTypedCalls(protoFile []byte) ([]byte, error)
}

// TestRunner abstracts the test tool execution.
type TestRunner interface {
	RunUnit() error
	RunE2E() error
}

// LocalEnvManager abstracts the local development environment.
type LocalEnvManager interface {
	Start() error
	Stop() error
	Reset() error
	Logs(follow bool, w io.Writer) error
}

// YAMLParser abstracts parsing of zombie.yaml.
type YAMLParser interface {
	Parse(path []byte) (*ClusterConfig, error)
}

// ClusterConfig represents the parsed contents of zombie.yaml.
type ClusterConfig struct {
	Version   []byte
	Platform  PlatformConfig
	Functions []FunctionConfig
}

// PlatformConfig represents the platform section of zombie.yaml.
type PlatformConfig struct {
	ZombieVersion []byte
	Hosts         []HostConfig
}

// HostConfig represents a host in zombie.yaml.
type HostConfig struct {
	IP             []byte
	SSHUser        []byte
	SSHFingerprint []byte
	Available      bool
}

// FunctionConfig represents a function in zombie.yaml.
type FunctionConfig struct {
	Name       []byte
	Source     []byte
	EntryPoint []byte
	ProtoFile  []byte
	Secrets    [][]byte
}
