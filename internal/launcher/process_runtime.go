package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

// Error values for the process-based launcher runtime.
var (
	// ErrProcessNotFound indicates the service process was not found.
	ErrProcessNotFound = errors.New("process runtime: not found")

	// ErrProcessAlreadyExists indicates a service with that ID exists.
	ErrProcessAlreadyExists = errors.New("process runtime: already exists")

	// ErrProcessNotStarted indicates the service has not been started.
	ErrProcessNotStarted = errors.New("process runtime: not started")
)

// processEntry tracks a managed service process.
type processEntry struct {
	id         []byte
	bundlePath []byte
	cmd        *exec.Cmd
	started    bool
	done       chan struct{}
	exitErr    error
	sockets    [5]launcherSocketPair
}

// launcherSocketPair holds the two ends of a Unix socketpair for a
// service's communication channel.
type launcherSocketPair struct {
	// Parent is the FD kept by the launcher.
	Parent *os.File
	// Child is the FD passed to the service process.
	Child *os.File
}

// ProcessRuntime is a ContainerRuntime that manages services as plain
// OS processes. This is the fallback when libcoffin is not available.
// Each service gets five socket pairs for logs/stats connections.
type ProcessRuntime struct {
	mu      sync.Mutex
	entries map[string]*processEntry
}

// NewProcessRuntime creates a process-based ContainerRuntime for the
// launcher. When the cgo_coffin build tag is not set, the launcher
// starts each service as a plain child process with socket pairs for
// inter-service communication.
func NewProcessRuntime() ContainerRuntime {
	return &ProcessRuntime{
		entries: make(map[string]*processEntry),
	}
}

// createLauncherSocketPairs creates five socket pairs for a service.
func createLauncherSocketPairs() ([5]launcherSocketPair, error) {
	var pairs [5]launcherSocketPair
	for i := 0; i < 5; i++ {
		fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
		if err != nil {
			for j := 0; j < i; j++ {
				pairs[j].Parent.Close()
				pairs[j].Child.Close()
			}
			return pairs, fmt.Errorf("socketpair %d: %w", i, err)
		}
		pairs[i] = launcherSocketPair{
			Parent: os.NewFile(uintptr(fds[0]), fmt.Sprintf("launcher-parent-%d", i)),
			Child:  os.NewFile(uintptr(fds[1]), fmt.Sprintf("launcher-child-%d", i)),
		}
	}
	return pairs, nil
}

// Create creates a service entry without starting it. It prepares socket
// pairs for the service.
func (pr *ProcessRuntime) Create(id []byte, bundlePath []byte) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	if _, exists := pr.entries[key]; exists {
		return ErrProcessAlreadyExists
	}

	pairs, err := createLauncherSocketPairs()
	if err != nil {
		return fmt.Errorf("create socket pairs: %w", err)
	}

	pr.entries[key] = &processEntry{
		id:         append([]byte(nil), id...),
		bundlePath: append([]byte(nil), bundlePath...),
		sockets:    pairs,
		done:       make(chan struct{}),
	}

	return nil
}

// Start starts a previously created service process. The five child-side
// socket FDs become FDs 3-7 in the child. Stdout and stderr are
// redirected to /dev/null.
func (pr *ProcessRuntime) Start(id []byte) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	e, ok := pr.entries[key]
	if !ok {
		return ErrProcessNotFound
	}

	if e.started {
		return nil
	}

	binaryPath := string(e.bundlePath)
	cmd := exec.Command(binaryPath)

	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("open /dev/null: %w", err)
	}
	cmd.Stdout = devNull
	cmd.Stderr = devNull

	cmd.ExtraFiles = make([]*os.File, 5)
	for i := 0; i < 5; i++ {
		cmd.ExtraFiles[i] = e.sockets[i].Child
	}

	if err := cmd.Start(); err != nil {
		devNull.Close()
		return fmt.Errorf("start process: %w", err)
	}

	e.cmd = cmd
	e.started = true

	// Close child-side FDs in the parent.
	for i := 0; i < 5; i++ {
		e.sockets[i].Child.Close()
	}
	devNull.Close()

	go func() {
		e.exitErr = cmd.Wait()
		close(e.done)
	}()

	return nil
}

// Kill sends a signal to a running service process.
func (pr *ProcessRuntime) Kill(id []byte, signal int) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	e, ok := pr.entries[key]
	if !ok {
		return ErrProcessNotFound
	}

	if e.cmd == nil || e.cmd.Process == nil {
		return ErrProcessNotStarted
	}

	err := syscall.Kill(e.cmd.Process.Pid, syscall.Signal(signal))
	if err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return fmt.Errorf("kill: %w", err)
	}
	return nil
}

// Delete removes a service and all its resources.
func (pr *ProcessRuntime) Delete(id []byte, force bool) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	e, ok := pr.entries[key]
	if !ok {
		return ErrProcessNotFound
	}

	if force && e.cmd != nil && e.cmd.Process != nil {
		_ = syscall.Kill(e.cmd.Process.Pid, syscall.SIGKILL)
	}

	// Close parent-side sockets.
	for i := 0; i < 5; i++ {
		if e.sockets[i].Parent != nil {
			e.sockets[i].Parent.Close()
		}
	}

	delete(pr.entries, key)
	return nil
}

// processStateResponse is the JSON structure for State output.
type processStateResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	PID    int    `json:"pid"`
}

// State returns the state of a service process as JSON.
func (pr *ProcessRuntime) State(id []byte) ([]byte, error) {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	e, ok := pr.entries[key]
	if !ok {
		return nil, ErrProcessNotFound
	}

	resp := processStateResponse{ID: key}

	if !e.started {
		resp.Status = "created"
	} else if e.cmd != nil && e.cmd.Process != nil {
		resp.PID = e.cmd.Process.Pid
		select {
		case <-e.done:
			resp.Status = "stopped"
		default:
			resp.Status = "running"
		}
	} else {
		resp.Status = "stopped"
	}

	data, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("marshal state: %w", err)
	}
	return data, nil
}
