// Package tombstone implements tombstone management for zombie-cfg.
// A tombstone is automatically created when an available host is offline
// longer than the TTL. Tombstones can also be created manually via CLI.
// Tombstone creation bypasses the quorum lock. When a tombstoned host
// returns, its configuration is merged. The tombstone is cleared when the
// quorum agrees after the host lock period ends.
package tombstone

import (
	"sync"
	"time"
)

// State represents the lifecycle state of a tombstone.
type State int

const (
	// StateActive means the tombstone is in effect.
	StateActive State = iota

	// StatePendingClear means the host is back and awaiting quorum
	// agreement to clear the tombstone.
	StatePendingClear

	// StateCleared means the tombstone has been removed.
	StateCleared
)

// Tombstone represents a tombstoned host.
type Tombstone struct {
	// HostID is the ID of the tombstoned host.
	HostID [16]byte

	// CreatedAt is when the tombstone was created.
	CreatedAt time.Time

	// Reason describes why the tombstone was created.
	Reason []byte

	// Manual indicates if this was created by an operator (not automatic).
	Manual bool

	// State is the current lifecycle state.
	State State

	// ReturnedAt is when the host came back online (if applicable).
	ReturnedAt time.Time
}

// Manager tracks tombstones for all hosts.
type Manager struct {
	mu         sync.Mutex
	tombstones map[[16]byte]*Tombstone
	ttl        time.Duration
	now        func() time.Time
}

// NewManager creates a tombstone manager with the given offline TTL.
func NewManager(ttl time.Duration) *Manager {
	return &Manager{
		tombstones: make(map[[16]byte]*Tombstone),
		ttl:        ttl,
		now:        time.Now,
	}
}

// CreateAutomatic creates an automatic tombstone for a host that has been
// offline longer than the TTL. This bypasses the quorum lock.
func (m *Manager) CreateAutomatic(hostID [16]byte, offlineSince time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.tombstones[hostID]; ok {
		return false // already tombstoned
	}

	elapsed := m.now().Sub(offlineSince)
	if elapsed < m.ttl {
		return false // not offline long enough
	}

	m.tombstones[hostID] = &Tombstone{
		HostID:    hostID,
		CreatedAt: m.now(),
		Reason:    []byte("automatic: offline exceeded TTL"),
		Manual:    false,
		State:     StateActive,
	}
	return true
}

// CreateManual creates a manual tombstone via operator CLI command.
func (m *Manager) CreateManual(hostID [16]byte, reason []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.tombstones[hostID] = &Tombstone{
		HostID:    hostID,
		CreatedAt: m.now(),
		Reason:    copyBytes(reason),
		Manual:    true,
		State:     StateActive,
	}
}

// HostReturned marks a tombstoned host as returned, moving it to pending
// clear status. Returns false if the host is not tombstoned.
func (m *Manager) HostReturned(hostID [16]byte) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	ts, ok := m.tombstones[hostID]
	if !ok || ts.State != StateActive {
		return false
	}

	ts.State = StatePendingClear
	ts.ReturnedAt = m.now()
	return true
}

// ClearTombstone clears a tombstone after quorum agreement and host lock
// period has ended.
func (m *Manager) ClearTombstone(hostID [16]byte) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	ts, ok := m.tombstones[hostID]
	if !ok {
		return false
	}

	ts.State = StateCleared
	delete(m.tombstones, hostID)
	return true
}

// Get returns the tombstone for a host, or nil if not tombstoned.
func (m *Manager) Get(hostID [16]byte) *Tombstone {
	m.mu.Lock()
	defer m.mu.Unlock()

	ts, ok := m.tombstones[hostID]
	if !ok {
		return nil
	}
	cp := *ts
	cp.Reason = copyBytes(ts.Reason)
	return &cp
}

// IsTombstoned reports whether a host is currently tombstoned (active or
// pending clear).
func (m *Manager) IsTombstoned(hostID [16]byte) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	ts, ok := m.tombstones[hostID]
	return ok && ts.State != StateCleared
}

// Count returns the number of active or pending tombstones.
func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.tombstones)
}

// All returns all current tombstones.
func (m *Manager) All() []Tombstone {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]Tombstone, 0, len(m.tombstones))
	for _, ts := range m.tombstones {
		cp := *ts
		cp.Reason = copyBytes(ts.Reason)
		out = append(out, cp)
	}
	return out
}

// copyBytes returns a copy of the given byte slice.
func copyBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp
}
