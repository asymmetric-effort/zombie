package lock

import (
	"sync"
)

// FunctionLock stops functions from starting, drains their replicas, and
// locks their configuration. This is used during MAJOR upgrades.
type FunctionLock struct {
	mu     sync.Mutex
	locked map[[16]byte]bool
}

// NewFunctionLock creates an empty function lock set.
func NewFunctionLock() *FunctionLock {
	return &FunctionLock{
		locked: make(map[[16]byte]bool),
	}
}

// Lock locks a function by ID, preventing it from starting and locking its
// configuration.
func (f *FunctionLock) Lock(functionID [16]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locked[functionID] = true
}

// Unlock unlocks a function by ID.
func (f *FunctionLock) Unlock(functionID [16]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.locked, functionID)
}

// IsLocked reports whether the given function is locked.
func (f *FunctionLock) IsLocked(functionID [16]byte) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.locked[functionID]
}

// Check returns ErrFunctionLocked if the given function is locked.
func (f *FunctionLock) Check(functionID [16]byte) error {
	if f.IsLocked(functionID) {
		return ErrFunctionLocked
	}
	return nil
}

// LockedFunctions returns the IDs of all locked functions.
func (f *FunctionLock) LockedFunctions() [][16]byte {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([][16]byte, 0, len(f.locked))
	for id := range f.locked {
		out = append(out, id)
	}
	return out
}

// Count returns the number of locked functions.
func (f *FunctionLock) Count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.locked)
}
