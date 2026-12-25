// Package namespace implements function namespaces for zombie-cfg. Each
// function gets its own Merkle tree, autonomous from the main configuration
// and from other functions. Namespaces are created on first use. All
// cfg.Get/Set/Delete/List operations are routed by function ID.
package namespace

import (
	"errors"
	"sync"

	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
)

var (
	// ErrKeyNotFound is returned when a key does not exist in a namespace.
	ErrKeyNotFound = errors.New("key not found in namespace")
)

// Manager manages per-function namespaces. Each namespace is an independent
// Merkle tree.
type Manager struct {
	mu          sync.Mutex
	namespaces  map[[16]byte]*merkle.Tree
	secretKeys  map[[16]byte]map[string]bool
	lockChecker LockChecker
}

// NewManager creates a new namespace manager.
func NewManager() *Manager {
	return &Manager{
		namespaces: make(map[[16]byte]*merkle.Tree),
		secretKeys: make(map[[16]byte]map[string]bool),
	}
}

// getOrCreate returns the Merkle tree for the given function ID, creating
// it on first use. Caller must hold m.mu.
func (m *Manager) getOrCreate(functionID [16]byte) *merkle.Tree {
	tree, ok := m.namespaces[functionID]
	if !ok {
		tree = merkle.NewTree()
		m.namespaces[functionID] = tree
	}
	return tree
}

// Get retrieves a value from a function's namespace.
func (m *Manager) Get(functionID [16]byte, key []byte) ([]byte, error) {
	m.mu.Lock()
	tree, ok := m.namespaces[functionID]
	m.mu.Unlock()

	if !ok {
		return nil, ErrKeyNotFound
	}

	v, found := tree.Get(key)
	if !found {
		return nil, ErrKeyNotFound
	}
	return v, nil
}

// LockChecker checks whether the namespace is locked. If locked, it returns
// an error (e.g. ErrQuorumLocked or ErrHostLocked). If unlocked, it returns nil.
type LockChecker interface {
	IsLocked() error
}

// SetLockChecker sets the lock checker for this manager. When set, all
// Set, Delete, and SetSecret calls will check the lock before writing.
func (m *Manager) SetLockChecker(lc LockChecker) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lockChecker = lc
}

// Set stores a value in a function's namespace. The namespace is created
// on first use. Returns an error if the namespace is locked.
func (m *Manager) Set(functionID [16]byte, key, value []byte) error {
	m.mu.Lock()
	if m.lockChecker != nil {
		if err := m.lockChecker.IsLocked(); err != nil {
			m.mu.Unlock()
			return err
		}
	}
	tree := m.getOrCreate(functionID)
	m.mu.Unlock()

	tree.Set(key, value)
	return nil
}

// SetSecret stores a value in a function's namespace and marks the key as
// a secret. Secret keys are excluded from List results. Returns an error
// if the namespace is locked.
func (m *Manager) SetSecret(functionID [16]byte, key, value []byte) error {
	m.mu.Lock()
	if m.lockChecker != nil {
		if err := m.lockChecker.IsLocked(); err != nil {
			m.mu.Unlock()
			return err
		}
	}
	tree := m.getOrCreate(functionID)
	if m.secretKeys[functionID] == nil {
		m.secretKeys[functionID] = make(map[string]bool)
	}
	m.secretKeys[functionID][string(key)] = true
	m.mu.Unlock()

	tree.Set(key, value)
	return nil
}

// Delete removes a key from a function's namespace. Returns an error if
// the namespace is locked.
func (m *Manager) Delete(functionID [16]byte, key []byte) error {
	m.mu.Lock()
	if m.lockChecker != nil {
		if err := m.lockChecker.IsLocked(); err != nil {
			m.mu.Unlock()
			return err
		}
	}
	tree, ok := m.namespaces[functionID]
	m.mu.Unlock()

	if !ok {
		return ErrKeyNotFound
	}
	if !tree.Delete(key) {
		return ErrKeyNotFound
	}
	return nil
}

// List returns all non-secret keys in a function's namespace.
// Keys marked as secrets via SetSecret are excluded.
func (m *Manager) List(functionID [16]byte) [][]byte {
	m.mu.Lock()
	tree, ok := m.namespaces[functionID]
	secrets := m.secretKeys[functionID]
	m.mu.Unlock()

	if !ok {
		return nil
	}
	allKeys := tree.Keys()
	if len(secrets) == 0 {
		return allKeys
	}
	filtered := make([][]byte, 0, len(allKeys))
	for _, k := range allKeys {
		if !secrets[string(k)] {
			filtered = append(filtered, k)
		}
	}
	return filtered
}

// RootHash returns the Merkle root hash of a function's namespace.
// Returns the empty hash if the namespace does not exist.
func (m *Manager) RootHash(functionID [16]byte) merkle.Hash {
	m.mu.Lock()
	tree, ok := m.namespaces[functionID]
	m.mu.Unlock()

	if !ok {
		return merkle.EmptyHash
	}
	return tree.RootHash()
}

// Exists reports whether a namespace exists for the given function.
func (m *Manager) Exists(functionID [16]byte) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.namespaces[functionID]
	return ok
}

// Count returns the number of active namespaces.
func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.namespaces)
}

// Tree returns the Merkle tree for a function's namespace, or nil if it
// does not exist.
func (m *Manager) Tree(functionID [16]byte) *merkle.Tree {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.namespaces[functionID]
}

// FunctionIDs returns the IDs of all functions that have namespaces.
func (m *Manager) FunctionIDs() [][16]byte {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([][16]byte, 0, len(m.namespaces))
	for id := range m.namespaces {
		out = append(out, id)
	}
	return out
}
