package secrets

import (
	"errors"
	"runtime"
	"sync"
)

// ErrDestroyed is returned when a destroyed Value is used.
var ErrDestroyed = errors.New("secret value has been destroyed")

// sharedState holds the internal state shared by all copies of a Value.
type sharedState struct {
	mu        sync.Mutex
	data      []byte
	destroyed bool
}

// Value wraps a byte slice that holds the plain text of a secret.
// All copies share the same bytes and state: if one copy is destroyed,
// all of them are.
type Value struct {
	state *sharedState
}

// NewValue creates a new Value from a byte slice.
// The bytes are copied to prevent external mutation.
// A GC finalizer is registered as a backstop to call Destroy.
func NewValue(data []byte) *Value {
	dataCopy := make([]byte, len(data))
	copy(dataCopy, data)

	v := &Value{
		state: &sharedState{
			data: dataCopy,
		},
	}

	// Register a GC finalizer as a backstop.
	runtime.SetFinalizer(v.state, func(s *sharedState) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.destroyed {
			for i := range s.data {
				s.data[i] = 0
			}
			s.destroyed = true
		}
	})

	// Track this value for DestroyAll.
	trackValue(v)

	return v
}

// Bytes returns the plain text bytes. Returns an error if the value
// has been destroyed.
func (v *Value) Bytes() ([]byte, error) {
	v.state.mu.Lock()
	defer v.state.mu.Unlock()

	if v.state.destroyed {
		return nil, ErrDestroyed
	}
	return v.state.data, nil
}

// Destroy overwrites the bytes with zeros. A second call is a no-op.
// After Destroy, all copies of this value return an error on use.
func (v *Value) Destroy() {
	v.state.mu.Lock()
	defer v.state.mu.Unlock()

	if v.state.destroyed {
		return
	}
	for i := range v.state.data {
		v.state.data[i] = 0
	}
	v.state.destroyed = true
}

// IsDestroyed returns whether this value has been destroyed.
func (v *Value) IsDestroyed() bool {
	v.state.mu.Lock()
	defer v.state.mu.Unlock()
	return v.state.destroyed
}

// Copy creates a new Value that shares the same underlying state.
// If one copy is destroyed, all copies are destroyed.
func (v *Value) Copy() *Value {
	return &Value{state: v.state}
}
