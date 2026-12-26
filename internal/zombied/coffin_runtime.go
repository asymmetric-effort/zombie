//go:build cgo_coffin

package zombied

import (
	"github.com/asymmetric-effort/zombie/internal/coffin"
)

// coffinRuntime is a ContainerRuntimeInterface backed by libcoffin via
// cgo. It provides real container isolation using Linux namespaces and
// cgroup v2 resource limits.
type coffinRuntime struct{}

// NewCoffinRuntime creates a ContainerRuntimeInterface that delegates to
// the libcoffin C library. This requires the cgo_coffin build tag and
// libcoffin.a to be compiled and linked.
func NewCoffinRuntime() ContainerRuntimeInterface {
	return &coffinRuntime{}
}

// Create creates a container without starting it.
func (cr *coffinRuntime) Create(id []byte, bundlePath []byte) error {
	return coffin.Create(id, bundlePath)
}

// Start starts a previously created container.
func (cr *coffinRuntime) Start(id []byte) error {
	return coffin.Start(id)
}

// Kill sends a signal to a running container.
func (cr *coffinRuntime) Kill(id []byte, signal int) error {
	return coffin.Kill(id, signal)
}

// Delete removes a container and all its resources.
func (cr *coffinRuntime) Delete(id []byte, force bool) error {
	return coffin.Delete(id, force)
}

// State returns the state of a container as a JSON byte slice.
func (cr *coffinRuntime) State(id []byte) ([]byte, error) {
	return coffin.State(id)
}

// SetMemoryLimit sets the cgroup v2 memory limit for a container.
func (cr *coffinRuntime) SetMemoryLimit(id []byte, bytes uint64) error {
	return coffin.SetMemoryLimit(id, bytes)
}

// SetCPULimit sets the cgroup v2 CPU bandwidth limit for a container.
func (cr *coffinRuntime) SetCPULimit(id []byte, quotaUsec uint64, periodUsec uint64) error {
	return coffin.SetCPULimit(id, quotaUsec, periodUsec)
}
