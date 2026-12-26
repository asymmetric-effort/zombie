package zombied

// ContainerRuntimeInterface abstracts libcoffin so the runtime can be tested
// without cgo. This mirrors launcher.ContainerRuntime but lives in the
// zombied package for the runtime's use.
type ContainerRuntimeInterface interface {
	// Create creates a container without starting it.
	Create(id []byte, bundlePath []byte) error
	// Start starts a previously created container.
	Start(id []byte) error
	// Kill sends a signal to a running container.
	Kill(id []byte, signal int) error
	// Delete removes a container and all its resources.
	Delete(id []byte, force bool) error
	// State returns the state of a container.
	State(id []byte) ([]byte, error)
	// SetMemoryLimit sets the cgroup v2 memory limit for a container.
	SetMemoryLimit(id []byte, bytes uint64) error
	// SetCPULimit sets the cgroup v2 CPU bandwidth limit for a container.
	SetCPULimit(id []byte, quotaUsec uint64, periodUsec uint64) error
}

// HubClient fetches function binaries from the local zombie-hub.
type HubClient interface {
	// FetchBinary retrieves the binary for the given function ID and
	// writes it to the specified path.
	FetchBinary(funcID []byte, destPath []byte) error
}

// ForwardWriter writes log or stats data to zombie-logs or zombie-stats.
type ForwardWriter interface {
	// Write sends data to the forwarding destination.
	Write(funcID []byte, data []byte) error
	// Close closes the writer.
	Close() error
}

// EdgeNotifier notifies zombie-edge about replica events.
type EdgeNotifier interface {
	// NotifyRuntimeExceeded tells zombie-edge to terminate connections
	// for a replica that exceeded its maximum runtime.
	NotifyRuntimeExceeded(replicaID []byte, funcID []byte) error
}

// CfgReader reads configuration from zombie-cfg.
type CfgReader interface {
	// ReadFunctionConfig reads the configuration for a function.
	ReadFunctionConfig(funcID []byte) (FunctionConfig, error)
}

// NewDefaultContainerRuntime returns a no-op ContainerRuntimeInterface for
// use where the real libcoffin is not available (e.g., testing or when
// cgo is not linked).
func NewDefaultContainerRuntime() ContainerRuntimeInterface {
	return &noopRuntime{}
}

// noopRuntime is a ContainerRuntimeInterface that does nothing. It is used
// as a placeholder when cgo/libcoffin is not available.
type noopRuntime struct{}

func (n *noopRuntime) Create(id []byte, bundlePath []byte) error       { return nil }
func (n *noopRuntime) Start(id []byte) error                           { return nil }
func (n *noopRuntime) Kill(id []byte, signal int) error                { return nil }
func (n *noopRuntime) Delete(id []byte, force bool) error              { return nil }
func (n *noopRuntime) State(id []byte) ([]byte, error)                 { return []byte("{}"), nil }
func (n *noopRuntime) SetMemoryLimit(id []byte, bytes uint64) error    { return nil }
func (n *noopRuntime) SetCPULimit(id []byte, q uint64, p uint64) error { return nil }

// ProcessRuntimeConfig holds configuration for the process-based container
// runtime.
type ProcessRuntimeConfig struct {
	// BundleDir is the directory where OCI bundles are stored.
	BundleDir []byte
}

// NewProcessRuntime creates a ContainerRuntimeInterface that executes
// function binaries as plain OS processes. This is the fallback runtime
// used when libcoffin is not available (no cgo_coffin build tag). Each
// container is a child process whose ExtraFiles carry the five socket
// pair FDs (3-7). Stdout and stderr are redirected to /dev/null.
func NewProcessRuntime(cfg ProcessRuntimeConfig) ContainerRuntimeInterface {
	return &processRuntime{
		config:     cfg,
		containers: make(map[string]*processContainer),
	}
}
