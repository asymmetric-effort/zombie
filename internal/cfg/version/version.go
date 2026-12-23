// Package version implements versioning, branching, and merging for
// zombie-cfg configuration changes. Each version has a root hash (the
// Merkle tree root after the change) and a parent hash (the version it
// was derived from). Branches allow concurrent changes that are later
// merged.
package version

import (
	"crypto/sha256"
	"encoding/binary"
	"sync"
	"time"
)

// Hash is a 32-byte SHA-256 hash identifying a version.
type Hash [32]byte

// EmptyHash represents a zero hash (the parent of the first version).
var EmptyHash Hash

// Version represents a single configuration version.
type Version struct {
	// RootHash is the Merkle tree root hash after this version's changes.
	RootHash Hash

	// ParentHash is the hash of the parent version.
	ParentHash Hash

	// Timestamp is when this version was created.
	Timestamp time.Time

	// BranchNumber is used for merge ordering (lower number wins).
	BranchNumber uint64

	// Entries holds the key/value pairs changed in this version.
	Entries map[string][]byte
}

// ComputeHash computes a deterministic hash for a version based on its
// parent hash, timestamp, and branch number.
func ComputeHash(parentHash Hash, timestamp time.Time, branchNumber uint64) Hash {
	h := sha256.New()
	h.Write(parentHash[:])
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(timestamp.UnixNano()))
	h.Write(ts[:])
	var bn [8]byte
	binary.BigEndian.PutUint64(bn[:], branchNumber)
	h.Write(bn[:])
	var out Hash
	copy(out[:], h.Sum(nil))
	return out
}

// History tracks a linear sequence of versions.
type History struct {
	mu       sync.Mutex
	versions []Version
	latest   Hash
}

// NewHistory creates an empty version history.
func NewHistory() *History {
	return &History{}
}

// Append adds a version to the history.
func (h *History) Append(v Version) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.versions = append(h.versions, v)
	h.latest = v.RootHash
}

// Latest returns the most recent version hash.
func (h *History) Latest() Hash {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.latest
}

// Len returns the number of versions in history.
func (h *History) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.versions)
}

// All returns a copy of all versions.
func (h *History) All() []Version {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Version, len(h.versions))
	copy(out, h.versions)
	return out
}
