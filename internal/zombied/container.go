package zombied

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
)

// SocketSet holds the five Unix sockets for a single replica.
type SocketSet struct {
	// Inbound carries requests from zombied to the function.
	Inbound net.Listener
	// Outbound carries responses from the function to zombied.
	Outbound net.Listener
	// Logs carries protobuf log records from the function.
	Logs net.Listener
	// Stats carries protobuf stats messages from the function.
	Stats net.Listener
	// Cfg carries configuration reads/writes between function and zombied.
	Cfg net.Listener
}

// Paths returns the filesystem paths of all five sockets.
func (s *SocketSet) Paths() [5][]byte {
	return [5][]byte{
		[]byte(s.Inbound.Addr().String()),
		[]byte(s.Outbound.Addr().String()),
		[]byte(s.Logs.Addr().String()),
		[]byte(s.Stats.Addr().String()),
		[]byte(s.Cfg.Addr().String()),
	}
}

// Close closes all five socket listeners.
func (s *SocketSet) Close() {
	if s.Inbound != nil {
		_ = s.Inbound.Close()
	}
	if s.Outbound != nil {
		_ = s.Outbound.Close()
	}
	if s.Logs != nil {
		_ = s.Logs.Close()
	}
	if s.Stats != nil {
		_ = s.Stats.Close()
	}
	if s.Cfg != nil {
		_ = s.Cfg.Close()
	}
}

// Cleanup removes the socket files from the filesystem.
func (s *SocketSet) Cleanup() {
	for _, p := range s.Paths() {
		_ = os.Remove(string(p))
	}
}

// FunctionConfig holds configuration for a function container.
type FunctionConfig struct {
	// BinaryPath is the path to the function binary in zombie-hub.
	BinaryPath []byte

	// MemoryLimitBytes is the cgroup v2 memory limit.
	MemoryLimitBytes uint64

	// CPUQuotaUsec is the cgroup v2 CPU quota in microseconds.
	CPUQuotaUsec uint64

	// CPUPeriodUsec is the cgroup v2 CPU period in microseconds.
	CPUPeriodUsec uint64

	// MaxRuntimeSec is the maximum runtime in seconds. If exceeded,
	// the replica is killed with SIGKILL and never retried.
	MaxRuntimeSec uint64

	// MaxReplicas is the maximum number of replicas of this function
	// on this host. Zero means no limit.
	MaxReplicas int

	// MaxRetries is the maximum number of retry attempts for crashes.
	MaxRetries int

	// EgressEnabled controls whether the replica has a virtual network
	// interface for egress.
	EgressEnabled bool

	// EgressRules are the egress networking rules for this function.
	EgressRules []EgressRule
}

// HostResourceLimits holds host-level aggregate resource limits.
type HostResourceLimits struct {
	// MaxReplicas is the maximum total replicas across all functions.
	MaxReplicas int

	// MaxMemoryBytes is the maximum aggregate memory for all replicas.
	MaxMemoryBytes uint64

	// MaxCPUQuotaUsec is the maximum aggregate CPU quota.
	MaxCPUQuotaUsec uint64
}

// Replica represents a running function container with its sockets.
type Replica struct {
	mu       sync.Mutex
	id       []byte
	funcID   []byte
	config   FunctionConfig
	sockets  *SocketSet
	stopped  bool
	exitCode int
	exitErr  error
	runtime  ContainerRuntimeInterface

	// parentFDs holds the parent-side FDs from socketpairs when using
	// the process runtime. These are used for direct frame routing
	// without going through Unix socket listeners.
	parentFDs [5]*os.File

	// Stdout is the path where the container's stdout is redirected.
	// Set to /dev/null to discard function stdout.
	Stdout []byte

	// Stderr is the path where the container's stderr is redirected.
	// Set to /dev/null to discard function stderr.
	Stderr []byte
}

// NewReplica creates a new function replica. It creates the container and
// sets up the five Unix sockets. The function binary is at BinaryPath in
// a read-only /opt/bin mount. stdout and stderr point to /dev/null.
func NewReplica(funcID []byte, cfg FunctionConfig, rtCfg RuntimeConfig) (*Replica, error) {
	id, err := generateReplicaID(funcID)
	if err != nil {
		return nil, fmt.Errorf("generate replica ID: %w", err)
	}

	rt := rtCfg.ContainerRuntime
	if rt == nil {
		rt = NewDefaultContainerRuntime()
	}

	rep := &Replica{
		id:      id,
		funcID:  append([]byte(nil), funcID...),
		config:  cfg,
		runtime: rt,
		Stdout:  []byte("/dev/null"),
		Stderr:  []byte("/dev/null"),
	}

	// Set up Unix sockets.
	sockets, err := createSocketSet(id)
	if err != nil {
		return nil, fmt.Errorf("create sockets: %w", err)
	}
	rep.sockets = sockets

	// Create and start the container.
	bundlePath := cfg.BinaryPath
	if err := rt.Create(id, bundlePath); err != nil {
		sockets.Close()
		sockets.Cleanup()
		return nil, fmt.Errorf("create container: %w", err)
	}

	// Set resource limits.
	if cfg.MemoryLimitBytes > 0 {
		if err := rt.SetMemoryLimit(id, cfg.MemoryLimitBytes); err != nil {
			_ = rt.Delete(id, true)
			sockets.Close()
			sockets.Cleanup()
			return nil, fmt.Errorf("set memory limit: %w", err)
		}
	}
	if cfg.CPUQuotaUsec > 0 {
		if err := rt.SetCPULimit(id, cfg.CPUQuotaUsec, cfg.CPUPeriodUsec); err != nil {
			_ = rt.Delete(id, true)
			sockets.Close()
			sockets.Cleanup()
			return nil, fmt.Errorf("set CPU limit: %w", err)
		}
	}

	if err := rt.Start(id); err != nil {
		_ = rt.Delete(id, true)
		sockets.Close()
		sockets.Cleanup()
		return nil, fmt.Errorf("start container: %w", err)
	}

	// If using the process runtime, retrieve the parent-side socket FDs
	// for direct frame routing.
	if pr, ok := rt.(*processRuntime); ok {
		fds, err := pr.ParentSocketFDs(id)
		if err == nil {
			rep.parentFDs = fds
		}
	}

	return rep, nil
}

// ID returns the unique identifier for this replica.
func (r *Replica) ID() []byte {
	return r.id
}

// FunctionID returns the function identifier for this replica.
func (r *Replica) FunctionID() []byte {
	return r.funcID
}

// Sockets returns the socket set for this replica.
func (r *Replica) Sockets() *SocketSet {
	return r.sockets
}

// Stop kills the container and cleans up sockets.
func (r *Replica) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.stopped {
		return
	}
	r.stopped = true

	_ = r.runtime.Kill(r.id, 9) // SIGKILL
	_ = r.runtime.Delete(r.id, true)
	r.sockets.Close()
	r.sockets.Cleanup()
}

// IsStopped reports whether the replica has been stopped.
func (r *Replica) IsStopped() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stopped
}

// ParentFDs returns the parent-side file descriptors for the five socket
// pairs. These are non-nil only when using the process runtime (which
// creates socketpairs instead of Unix socket listeners). The five FDs
// correspond to: inbound, outbound, logs, stats, cfg.
func (r *Replica) ParentFDs() [5]*os.File {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.parentFDs
}

// createSocketSet creates five Unix sockets in a temporary directory for
// the given replica ID.
func createSocketSet(replicaID []byte) (*SocketSet, error) {
	dir := os.TempDir()
	prefix := string(replicaID)

	names := [5][]byte{
		[]byte("inbound"),
		[]byte("outbound"),
		[]byte("logs"),
		[]byte("stats"),
		[]byte("cfg"),
	}

	listeners := make([]net.Listener, 5)
	for i, name := range names {
		path := fmt.Sprintf("%s/%s-%s.sock", dir, prefix, string(name))
		_ = os.Remove(path) // Remove stale socket.
		ln, err := net.Listen("unix", path)
		if err != nil {
			// Clean up already-created sockets.
			for j := 0; j < i; j++ {
				_ = listeners[j].Close()
				_ = os.Remove(listeners[j].Addr().String())
			}
			return nil, fmt.Errorf("listen %s: %w", string(name), err)
		}
		listeners[i] = ln
	}

	return &SocketSet{
		Inbound:  listeners[0],
		Outbound: listeners[1],
		Logs:     listeners[2],
		Stats:    listeners[3],
		Cfg:      listeners[4],
	}, nil
}

// generateReplicaID generates a unique replica ID from the function ID
// and random bytes.
func generateReplicaID(funcID []byte) ([]byte, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return nil, errors.New("generate replica ID: insufficient entropy")
	}
	id := make([]byte, 0, len(funcID)+1+16)
	id = append(id, funcID...)
	id = append(id, '-')
	id = append(id, []byte(hex.EncodeToString(buf[:]))...)
	return id, nil
}
