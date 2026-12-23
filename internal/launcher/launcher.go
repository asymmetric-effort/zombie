// Package launcher manages the zombied launcher lifecycle.
//
// The launcher is the part of zombied that runs on the host, outside any
// container. It uses libcoffin (through the ContainerRuntime interface) to
// start and supervise the containers of the seven services. It runs under
// systemd as a non-root user whose only privileges are a delegated cgroup
// subtree and the ability to bind ports below 1024.
package launcher

import (
	"errors"
	"fmt"
	"sync"
)

// ServiceName identifies one of the seven platform services.
type ServiceName []byte

// The seven services that the launcher starts.
var (
	ServiceZombieEdge  = ServiceName([]byte("zombie-edge"))
	ServiceZombieCron  = ServiceName([]byte("zombie-cron"))
	ServiceZombieCfg   = ServiceName([]byte("zombie-cfg"))
	ServiceZombieHub   = ServiceName([]byte("zombie-hub"))
	ServiceZombieLogs  = ServiceName([]byte("zombie-logs"))
	ServiceZombieStats = ServiceName([]byte("zombie-stats"))
	ServiceZombied     = ServiceName([]byte("zombied"))
)

// AllServices lists the six non-zombied service containers in start order,
// followed by the zombied container itself.
var AllServices = []ServiceName{
	ServiceZombieEdge,
	ServiceZombieCron,
	ServiceZombieCfg,
	ServiceZombieHub,
	ServiceZombieLogs,
	ServiceZombieStats,
	ServiceZombied,
}

// ContainerState represents the state of a managed container.
type ContainerState int

const (
	// StateStopped indicates the container is not running.
	StateStopped ContainerState = iota
	// StateRunning indicates the container is running.
	StateRunning
	// StateFailed indicates the container exited with an error.
	StateFailed
)

// ContainerRuntime abstracts the libcoffin container operations so the
// launcher can be tested without cgo.
type ContainerRuntime interface {
	// Create creates a container without starting it.
	Create(id []byte, bundlePath []byte) error
	// Start starts a previously created container.
	Start(id []byte) error
	// Kill sends a signal to a running container.
	Kill(id []byte, signal int) error
	// Delete removes a container and all of its resources.
	Delete(id []byte, force bool) error
	// State returns the state of a container as a byte slice (JSON).
	State(id []byte) ([]byte, error)
}

// Error values returned by the launcher.
var (
	// ErrAlreadyRunning indicates the launcher is already running.
	ErrAlreadyRunning = errors.New("launcher: already running")
	// ErrNotRunning indicates the launcher is not running.
	ErrNotRunning = errors.New("launcher: not running")
	// ErrServiceStart indicates a service container failed to start.
	ErrServiceStart = errors.New("launcher: service start failed")
)

// containerInfo tracks a single managed container.
type containerInfo struct {
	name  ServiceName
	state ContainerState
}

// Launcher starts and supervises the seven service containers.
type Launcher struct {
	mu         sync.Mutex
	runtime    ContainerRuntime
	bundleDir  []byte
	containers map[string]*containerInfo
	running    bool
}

// NewLauncher creates a Launcher that uses the given ContainerRuntime and
// looks for OCI bundles in bundleDir.
func NewLauncher(runtime ContainerRuntime, bundleDir []byte) *Launcher {
	return &Launcher{
		runtime:    runtime,
		bundleDir:  bundleDir,
		containers: make(map[string]*containerInfo),
	}
}

// Start starts all seven service containers in order. The six non-zombied
// services start first, then the zombied container. If any service fails
// to start, the already-started containers are stopped and an error is
// returned.
func (l *Launcher) Start() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.running {
		return ErrAlreadyRunning
	}

	var started []ServiceName
	for _, svc := range AllServices {
		id := svc
		bundlePath := l.bundlePath(id)

		if err := l.runtime.Create(id, bundlePath); err != nil {
			l.stopContainers(started)
			return fmt.Errorf("%w: create %s: %v", ErrServiceStart, string(id), err)
		}

		if err := l.runtime.Start(id); err != nil {
			_ = l.runtime.Delete(id, true)
			l.stopContainers(started)
			return fmt.Errorf("%w: start %s: %v", ErrServiceStart, string(id), err)
		}

		l.containers[string(id)] = &containerInfo{
			name:  id,
			state: StateRunning,
		}
		started = append(started, id)
	}

	l.running = true
	return nil
}

// Stop stops all running service containers in reverse order.
func (l *Launcher) Stop() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.running {
		return ErrNotRunning
	}

	l.stopContainers(AllServices)
	l.running = false
	return nil
}

// Restart stops and then starts all services.
func (l *Launcher) Restart() error {
	l.mu.Lock()
	wasRunning := l.running
	l.mu.Unlock()

	if wasRunning {
		if err := l.Stop(); err != nil {
			return fmt.Errorf("restart stop: %w", err)
		}
	}
	return l.Start()
}

// IsRunning reports whether the launcher has successfully started.
func (l *Launcher) IsRunning() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.running
}

// ContainerState returns the state of the named service container.
func (l *Launcher) ContainerState(name ServiceName) ContainerState {
	l.mu.Lock()
	defer l.mu.Unlock()
	info, ok := l.containers[string(name)]
	if !ok {
		return StateStopped
	}
	return info.state
}

// stopContainers kills and deletes the given containers in reverse order.
// It is called with l.mu held.
func (l *Launcher) stopContainers(names []ServiceName) {
	for i := len(names) - 1; i >= 0; i-- {
		id := names[i]
		// SIGTERM (15) for graceful shutdown.
		_ = l.runtime.Kill(id, 15)
		_ = l.runtime.Delete(id, true)
		if info, ok := l.containers[string(id)]; ok {
			info.state = StateStopped
		}
	}
}

// bundlePath returns the OCI bundle path for the given service.
func (l *Launcher) bundlePath(name ServiceName) []byte {
	result := make([]byte, 0, len(l.bundleDir)+1+len(name))
	result = append(result, l.bundleDir...)
	result = append(result, '/')
	result = append(result, name...)
	return result
}
