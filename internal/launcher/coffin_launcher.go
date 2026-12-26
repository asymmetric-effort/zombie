//go:build cgo_coffin

package launcher

import (
	"github.com/asymmetric-effort/zombie/internal/coffin"
)

// coffinLauncherRuntime is a ContainerRuntime backed by libcoffin for
// the launcher. It provides real container isolation for the seven
// platform services.
type coffinLauncherRuntime struct{}

// NewCoffinLauncherRuntime creates a ContainerRuntime backed by libcoffin.
// This requires the cgo_coffin build tag and libcoffin.a to be compiled.
func NewCoffinLauncherRuntime() ContainerRuntime {
	return &coffinLauncherRuntime{}
}

// Create creates a service container without starting it.
func (cr *coffinLauncherRuntime) Create(id []byte, bundlePath []byte) error {
	return coffin.Create(id, bundlePath)
}

// Start starts a previously created service container.
func (cr *coffinLauncherRuntime) Start(id []byte) error {
	return coffin.Start(id)
}

// Kill sends a signal to a running service container.
func (cr *coffinLauncherRuntime) Kill(id []byte, signal int) error {
	return coffin.Kill(id, signal)
}

// Delete removes a service container and all its resources.
func (cr *coffinLauncherRuntime) Delete(id []byte, force bool) error {
	return coffin.Delete(id, force)
}

// State returns the state of a service container as JSON.
func (cr *coffinLauncherRuntime) State(id []byte) ([]byte, error) {
	return coffin.State(id)
}
