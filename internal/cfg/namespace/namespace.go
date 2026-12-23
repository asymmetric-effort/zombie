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
	mu         sync.Mutex
	namespaces map[[16]byte]*merkle.Tree
}

// NewManager creates a new namespace manager.
func NewManager() *Manager {
	return &Manager{
		namespaces: make(map[[16]byte]*merkle.Tree),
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

// Set stores a value in a function's namespace. The namespace is created
// on first use.
func (m *Manager) Set(functionID [16]byte, key, value []byte) {
	m.mu.Lock()
	tree := m.getOrCreate(functionID)
	m.mu.Unlock()

	tree.Set(key, value)
}

// Delete removes a key from a function's namespace.
func (m *Manager) Delete(functionID [16]byte, key []byte) error {
	m.mu.Lock()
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

// List returns all keys in a function's namespace.
func (m *Manager) List(functionID [16]byte) [][]byte {
	m.mu.Lock()
	tree, ok := m.namespaces[functionID]
	m.mu.Unlock()

	if !ok {
		return nil
	}
	return tree.Keys()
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
