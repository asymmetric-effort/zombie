package hub

import (
	"sync"
)

// VersionState represents the deployment state of a binary version.
type VersionState int

const (
	// VersionPending means the version is being replicated but not yet
	// available for invocation.
	VersionPending VersionState = iota
	// VersionActive means quorum has the version and it is invokable.
	VersionActive
	// VersionSuperseded means a newer version reached quorum and this
	// version is now the previous active version.
	VersionSuperseded
)

// VersionInfo tracks a single version of a binary across the cluster.
type VersionInfo struct {
	// Hash is the SHA-256 hash of the binary.
	Hash [32]byte
	// Hosts is the set of host IDs that have this version.
	Hosts map[string]bool
	// State is the current deployment state.
	State VersionState
}

// VersionTracker tracks which hosts have which binary versions and
// manages quorum-based version switching. A new version is not
// invokable until a quorum of hosts have it. Once quorum is reached
// the version becomes active and the old version serves until then.
type VersionTracker struct {
	mu sync.RWMutex
	// quorum is the number of hosts needed to activate a version.
	quorum int
	// versions maps logical name to an ordered list of versions
	// (newest last).
	versions map[string][]*VersionInfo
	// active maps logical name to the currently active version hash.
	active map[string][32]byte
}

// NewVersionTracker creates a tracker with the given quorum size.
func NewVersionTracker(quorum int) *VersionTracker {
	if quorum < 1 {
		quorum = 1
	}
	return &VersionTracker{
		quorum:   quorum,
		versions: make(map[string][]*VersionInfo),
		active:   make(map[string][32]byte),
	}
}

// SetQuorum updates the quorum size. It re-evaluates all pending
// versions to see if any now meet quorum.
func (vt *VersionTracker) SetQuorum(q int) {
	if q < 1 {
		q = 1
	}
	vt.mu.Lock()
	defer vt.mu.Unlock()
	vt.quorum = q
	// Re-evaluate pending versions.
	for name := range vt.versions {
		vt.evaluateQuorum(name)
	}
}

// Quorum returns the current quorum size.
func (vt *VersionTracker) Quorum() int {
	vt.mu.RLock()
	defer vt.mu.RUnlock()
	return vt.quorum
}

// RecordVersion records that a host has a particular version of a binary.
// If the version reaches quorum, it becomes active automatically.
func (vt *VersionTracker) RecordVersion(logicalName []byte, hash [32]byte, hostID []byte) {
	vt.mu.Lock()
	defer vt.mu.Unlock()

	key := string(logicalName)
	versions := vt.versions[key]

	// Find or create the version entry.
	var vi *VersionInfo
	for _, v := range versions {
		if v.Hash == hash {
			vi = v
			break
		}
	}
	if vi == nil {
		vi = &VersionInfo{
			Hash:  hash,
			Hosts: make(map[string]bool),
			State: VersionPending,
		}
		vt.versions[key] = append(versions, vi)
	}

	vi.Hosts[string(hostID)] = true
	vt.evaluateQuorum(key)
}

// evaluateQuorum checks if any pending version for a logical name has
// reached quorum. Must be called with vt.mu held.
func (vt *VersionTracker) evaluateQuorum(logicalName string) {
	versions := vt.versions[logicalName]
	// Iterate from newest to oldest; the first pending version that
	// reaches quorum becomes active.
	for i := len(versions) - 1; i >= 0; i-- {
		vi := versions[i]
		if vi.State == VersionPending && len(vi.Hosts) >= vt.quorum {
			// Supersede the current active version.
			currentActive := vt.active[logicalName]
			for _, v := range versions {
				if v.Hash == currentActive && v.State == VersionActive {
					v.State = VersionSuperseded
				}
			}
			vi.State = VersionActive
			vt.active[logicalName] = vi.Hash
			break
		}
	}
}

// ActiveVersion returns the hash of the currently active (invokable)
// version for a logical name. The second return value is false if no
// version is active.
func (vt *VersionTracker) ActiveVersion(logicalName []byte) ([32]byte, bool) {
	vt.mu.RLock()
	defer vt.mu.RUnlock()
	h, ok := vt.active[string(logicalName)]
	return h, ok
}

// IsActive reports whether the given version is the active version.
func (vt *VersionTracker) IsActive(logicalName []byte, hash [32]byte) bool {
	vt.mu.RLock()
	defer vt.mu.RUnlock()
	h, ok := vt.active[string(logicalName)]
	return ok && h == hash
}

// VersionsFor returns all tracked versions for a logical name.
func (vt *VersionTracker) VersionsFor(logicalName []byte) []VersionInfo {
	vt.mu.RLock()
	defer vt.mu.RUnlock()
	versions := vt.versions[string(logicalName)]
	out := make([]VersionInfo, len(versions))
	for i, v := range versions {
		out[i] = VersionInfo{
			Hash:  v.Hash,
			Hosts: copyHostSet(v.Hosts),
			State: v.State,
		}
	}
	return out
}

// HostsWithVersion returns the set of host IDs that have a particular version.
func (vt *VersionTracker) HostsWithVersion(logicalName []byte, hash [32]byte) [][]byte {
	vt.mu.RLock()
	defer vt.mu.RUnlock()
	for _, v := range vt.versions[string(logicalName)] {
		if v.Hash == hash {
			hosts := make([][]byte, 0, len(v.Hosts))
			for h := range v.Hosts {
				hosts = append(hosts, []byte(h))
			}
			return hosts
		}
	}
	return nil
}

// AllLogicalNames returns all logical names that have tracked versions.
func (vt *VersionTracker) AllLogicalNames() [][]byte {
	vt.mu.RLock()
	defer vt.mu.RUnlock()
	names := make([][]byte, 0, len(vt.versions))
	for name := range vt.versions {
		names = append(names, []byte(name))
	}
	return names
}

func copyHostSet(m map[string]bool) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
