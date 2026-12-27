package zombied

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
)

// Error values returned by the runtime.
var (
	// ErrRuntimeStopped indicates the runtime has been stopped.
	ErrRuntimeStopped = errors.New("zombied: runtime stopped")
)

// RuntimeConfig holds configuration for the zombied runtime.
type RuntimeConfig struct {
	// HealthAddr is the address for the health check endpoint.
	HealthAddr []byte

	// SocketPath is the Unix socket path for requests from zombie-edge.
	// Defaults to /var/run/zombie/zombied.sock.
	SocketPath []byte

	// HubClient fetches function binaries from zombie-hub.
	HubClient HubClient

	// ContainerRuntime manages function containers.
	ContainerRuntime ContainerRuntimeInterface

	// LogForwarder forwards function logs to zombie-logs.
	LogForwarder ForwardWriter

	// StatsForwarder forwards function stats to zombie-stats.
	StatsForwarder ForwardWriter

	// HostLimits are the aggregate resource limits for this host.
	HostLimits HostResourceLimits

	// CfgReader reads function configuration from zombie-cfg.
	CfgReader CfgReader
}

// Runtime is the main zombied runtime that orchestrates function containers.
type Runtime struct {
	mu       sync.Mutex
	config   RuntimeConfig
	health   *HealthChecker
	replicas map[string]*Replica
	stopped  bool
	server   *Server

	// healthListener and healthServer serve the health check endpoint.
	healthListener net.Listener
	healthServer   *http.Server
}

// NewRuntime creates a Runtime with the given configuration. If no
// ContainerRuntime is provided, it creates a process-based runtime that
// executes function binaries as plain OS processes with socket pairs for
// IPC. When the cgo_coffin build tag is set, use NewCoffinRuntime()
// instead for real container isolation.
func NewRuntime(cfg RuntimeConfig) *Runtime {
	if cfg.ContainerRuntime == nil {
		cfg.ContainerRuntime = NewProcessRuntime(ProcessRuntimeConfig{})
	}
	return &Runtime{
		config:   cfg,
		health:   NewHealthChecker(),
		replicas: make(map[string]*Replica),
	}
}

// Run starts the runtime, including the health check server and the
// request routing server. It blocks until the runtime is stopped, and then
// returns nil. It returns ErrRuntimeStopped if the runtime was stopped before.
func (r *Runtime) Run() error {
	if err := r.start(); err != nil {
		return err
	}
	if err := r.healthServer.Serve(r.healthListener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("zombied: health server: %w", err)
	}
	return nil
}

// start opens the sockets of the runtime. If one of them cannot be opened, it
// leaves none open.
func (r *Runtime) start() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.stopped {
		return ErrRuntimeStopped
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", HealthHandler(r.health))

	addr := string(r.config.HealthAddr)
	if addr == "" {
		addr = ":8080"
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("zombied: start health server: %w", err)
	}

	// Start the request routing server for zombie-edge connections.
	server := NewServer(ServerConfig{
		SocketPath: r.config.SocketPath,
		Runtime:    r,
		CfgReader:  r.config.CfgReader,
	})
	if err := server.Start(); err != nil {
		_ = listener.Close()
		return fmt.Errorf("zombied: start request server: %w", err)
	}

	r.server = server
	r.healthListener = listener
	r.healthServer = &http.Server{Handler: mux}
	r.health.SetHealthy(true)
	return nil
}

// Stop gracefully stops the runtime, request server, and all replicas.
func (r *Runtime) Stop() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.stopped = true
	r.health.SetHealthy(false)

	if r.server != nil {
		r.server.Stop()
		// Run closes the listener if it did not serve it yet.
		_ = r.healthServer.Close()
	}

	// Stop all replicas.
	for id, rep := range r.replicas {
		rep.Stop()
		delete(r.replicas, id)
	}
	return nil
}

// StartReplica creates and starts a function replica.
func (r *Runtime) StartReplica(funcID []byte, cfg FunctionConfig) (*Replica, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.stopped {
		return nil, ErrRuntimeStopped
	}

	// Check host-level aggregate limits.
	if err := r.checkHostLimits(cfg); err != nil {
		return nil, err
	}

	// Check per-function replica limit.
	count := r.replicaCountForFunction(funcID)
	if cfg.MaxReplicas > 0 && count >= cfg.MaxReplicas {
		return nil, fmt.Errorf("zombied: replica limit reached for %s (%d/%d)",
			string(funcID), count, cfg.MaxReplicas)
	}

	rep, err := NewReplica(funcID, cfg, r.config)
	if err != nil {
		return nil, fmt.Errorf("zombied: create replica: %w", err)
	}

	r.replicas[string(rep.ID())] = rep
	return rep, nil
}

// RemoveReplica removes a replica from tracking.
func (r *Runtime) RemoveReplica(replicaID []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.replicas, string(replicaID))
}

// ReplicaCount returns the total number of active replicas.
func (r *Runtime) ReplicaCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.replicas)
}

// replicaCountForFunction returns the number of replicas for a function.
// Caller must hold r.mu.
func (r *Runtime) replicaCountForFunction(funcID []byte) int {
	count := 0
	for _, rep := range r.replicas {
		if string(rep.FunctionID()) == string(funcID) {
			count++
		}
	}
	return count
}

// checkHostLimits verifies the new replica would not exceed host-level limits.
// Caller must hold r.mu.
func (r *Runtime) checkHostLimits(cfg FunctionConfig) error {
	limits := r.config.HostLimits

	if limits.MaxReplicas > 0 && len(r.replicas) >= limits.MaxReplicas {
		return errors.New("zombied: host replica limit reached")
	}

	// Check aggregate memory.
	if limits.MaxMemoryBytes > 0 {
		var total uint64
		for _, rep := range r.replicas {
			total += rep.config.MemoryLimitBytes
		}
		if total+cfg.MemoryLimitBytes > limits.MaxMemoryBytes {
			return errors.New("zombied: host memory limit would be exceeded")
		}
	}

	// Check aggregate CPU.
	if limits.MaxCPUQuotaUsec > 0 {
		var total uint64
		for _, rep := range r.replicas {
			total += rep.config.CPUQuotaUsec
		}
		if total+cfg.CPUQuotaUsec > limits.MaxCPUQuotaUsec {
			return errors.New("zombied: host CPU limit would be exceeded")
		}
	}

	return nil
}
