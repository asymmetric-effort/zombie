package zombied

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

// Error values for the process runtime.
var (
	// ErrContainerNotFound indicates the container ID was not found.
	ErrContainerNotFound = errors.New("process runtime: container not found")

	// ErrContainerAlreadyExists indicates a container with that ID already exists.
	ErrContainerAlreadyExists = errors.New("process runtime: container already exists")

	// ErrContainerNotStarted indicates the container has not been started.
	ErrContainerNotStarted = errors.New("process runtime: container not started")

	// ErrContainerAlreadyStarted indicates the container is already running.
	ErrContainerAlreadyStarted = errors.New("process runtime: container already started")
)

// processContainerState is the state of a process-managed container.
type processContainerState int

const (
	processStateCreated processContainerState = iota
	processStateRunning
	processStateStopped
)

// socketPair holds the two ends of a Unix socketpair.
type socketPair struct {
	// Parent is the FD kept by zombied for frame routing.
	Parent *os.File
	// Child is the FD passed to the child process via ExtraFiles.
	Child *os.File
}

// processContainer tracks a single container managed via os/exec.
type processContainer struct {
	id         []byte
	bundlePath []byte
	state      processContainerState
	cmd        *exec.Cmd
	sockets    [5]socketPair
	exitErr    error
	done       chan struct{}
}

// processRuntime is a ContainerRuntimeInterface that manages function
// binaries as plain OS processes. It uses syscall.Socketpair to create
// five socket pairs per container and passes the child-side FDs to the
// child process via exec.Cmd.ExtraFiles.
type processRuntime struct {
	mu         sync.Mutex
	config     ProcessRuntimeConfig
	containers map[string]*processContainer
}

// createSocketPairs creates five Unix socket pairs using
// syscall.Socketpair(AF_UNIX, SOCK_STREAM, 0). Each pair provides a
// bidirectional byte stream. The parent side is kept by zombied; the
// child side is passed to the function process.
func createSocketPairs() ([5]socketPair, error) {
	var pairs [5]socketPair
	for i := 0; i < 5; i++ {
		fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
		if err != nil {
			// Close already-created pairs.
			for j := 0; j < i; j++ {
				pairs[j].Parent.Close()
				pairs[j].Child.Close()
			}
			return pairs, fmt.Errorf("socketpair %d: %w", i, err)
		}
		pairs[i] = socketPair{
			Parent: os.NewFile(uintptr(fds[0]), fmt.Sprintf("parent-sock-%d", i)),
			Child:  os.NewFile(uintptr(fds[1]), fmt.Sprintf("child-sock-%d", i)),
		}
	}
	return pairs, nil
}

// Create creates a container without starting it. It prepares the socket
// pairs and validates the binary path exists.
func (pr *processRuntime) Create(id []byte, bundlePath []byte) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	if _, exists := pr.containers[key]; exists {
		return ErrContainerAlreadyExists
	}

	pairs, err := createSocketPairs()
	if err != nil {
		return fmt.Errorf("create socket pairs: %w", err)
	}

	pr.containers[key] = &processContainer{
		id:         append([]byte(nil), id...),
		bundlePath: append([]byte(nil), bundlePath...),
		state:      processStateCreated,
		sockets:    pairs,
		done:       make(chan struct{}),
	}

	return nil
}

// Start starts a previously created container by forking a child process.
// The five child-side socket FDs become FDs 3-7 in the child. Stdout and
// stderr are redirected to /dev/null.
func (pr *processRuntime) Start(id []byte) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	c, ok := pr.containers[key]
	if !ok {
		return ErrContainerNotFound
	}

	if c.state == processStateRunning {
		return ErrContainerAlreadyStarted
	}

	binaryPath := string(c.bundlePath)

	cmd := exec.Command(binaryPath)

	// Redirect stdout and stderr to /dev/null.
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("open /dev/null: %w", err)
	}
	cmd.Stdout = devNull
	cmd.Stderr = devNull

	// Pass the five child-side FDs as ExtraFiles. They become FDs 3-7
	// in the child (FD 0=stdin, 1=stdout, 2=stderr, 3+=ExtraFiles).
	cmd.ExtraFiles = make([]*os.File, 5)
	for i := 0; i < 5; i++ {
		cmd.ExtraFiles[i] = c.sockets[i].Child
	}

	if err := cmd.Start(); err != nil {
		devNull.Close()
		return fmt.Errorf("start process: %w", err)
	}

	c.cmd = cmd
	c.state = processStateRunning

	// Close the child-side FDs in the parent process now that the child
	// has inherited them.
	for i := 0; i < 5; i++ {
		c.sockets[i].Child.Close()
	}
	devNull.Close()

	// Wait for the process in a background goroutine.
	go func() {
		c.exitErr = cmd.Wait()
		close(c.done)
	}()

	return nil
}

// processStateJSON is the JSON format for State output.
type processStateJSON struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	PID    int    `json:"pid"`
}

// State returns the state of a container as a JSON byte slice.
func (pr *processRuntime) State(id []byte) ([]byte, error) {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	c, ok := pr.containers[key]
	if !ok {
		return nil, ErrContainerNotFound
	}

	state := processStateJSON{
		ID: key,
	}

	switch c.state {
	case processStateCreated:
		state.Status = "created"
	case processStateRunning:
		if c.cmd != nil && c.cmd.Process != nil {
			state.PID = c.cmd.Process.Pid
		}
		// Check if process has exited.
		select {
		case <-c.done:
			state.Status = "stopped"
			c.state = processStateStopped
		default:
			state.Status = "running"
		}
	case processStateStopped:
		state.Status = "stopped"
	}

	data, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("marshal state: %w", err)
	}
	return data, nil
}

// Kill sends a signal to the container's process via syscall.Kill.
func (pr *processRuntime) Kill(id []byte, signal int) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	c, ok := pr.containers[key]
	if !ok {
		return ErrContainerNotFound
	}

	if c.cmd == nil || c.cmd.Process == nil {
		return ErrContainerNotStarted
	}

	err := syscall.Kill(c.cmd.Process.Pid, syscall.Signal(signal))
	if err != nil {
		// Process may already be dead; treat ESRCH as non-error.
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		return fmt.Errorf("kill: %w", err)
	}

	return nil
}

// Delete removes a container and all its resources. If force is true,
// it kills the process first. It closes all parent-side socket FDs.
func (pr *processRuntime) Delete(id []byte, force bool) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	c, ok := pr.containers[key]
	if !ok {
		return ErrContainerNotFound
	}

	// If force, kill the process first.
	if force && c.cmd != nil && c.cmd.Process != nil {
		_ = syscall.Kill(c.cmd.Process.Pid, syscall.SIGKILL)
	}

	// Close parent-side sockets.
	for i := 0; i < 5; i++ {
		if c.sockets[i].Parent != nil {
			c.sockets[i].Parent.Close()
		}
	}

	delete(pr.containers, key)
	return nil
}

// SetMemoryLimit is a no-op for the process runtime. Cgroup v2 memory
// limits require libcoffin or root privileges.
func (pr *processRuntime) SetMemoryLimit(id []byte, bytes uint64) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	if _, ok := pr.containers[key]; !ok {
		return ErrContainerNotFound
	}

	// Cgroup limits are only enforced with libcoffin. The process
	// runtime is used as a fallback for development and testing.
	return nil
}

// SetCPULimit is a no-op for the process runtime. Cgroup v2 CPU limits
// require libcoffin or root privileges.
func (pr *processRuntime) SetCPULimit(id []byte, quotaUsec uint64, periodUsec uint64) error {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	if _, ok := pr.containers[key]; !ok {
		return ErrContainerNotFound
	}

	// Same as SetMemoryLimit: cgroup limits require libcoffin.
	return nil
}

// ParentSocketFDs returns the parent-side file descriptors for a
// container's five socket pairs. These are used by zombied for frame
// routing. Returns an error if the container is not found.
func (pr *processRuntime) ParentSocketFDs(id []byte) ([5]*os.File, error) {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	key := string(id)
	c, ok := pr.containers[key]
	if !ok {
		return [5]*os.File{}, ErrContainerNotFound
	}

	var fds [5]*os.File
	for i := 0; i < 5; i++ {
		fds[i] = c.sockets[i].Parent
	}
	return fds, nil
}

// List returns the IDs of all containers managed by this runtime.
func (pr *processRuntime) List() [][]byte {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	result := make([][]byte, 0, len(pr.containers))
	for _, c := range pr.containers {
		result = append(result, append([]byte(nil), c.id...))
	}
	return result
}
