// Package merkle implements a Merkle tree for zombie-cfg configuration
// replication. Each leaf is a key/value pair. The root hash changes when
// any value is added, removed, or modified. Two trees can be compared by
// root hash and walked to find differing keys.
package merkle

import (
	"bytes"
	"crypto/sha256"
	"sort"
	"sync"
)

// Hash is a 32-byte SHA-256 hash.
type Hash [32]byte

// EmptyHash is the hash of an empty tree.
var EmptyHash Hash

// node is an internal Merkle tree node.
type node struct {
	hash  Hash
	left  *node
	right *node
	// leaf is non-nil only for leaf nodes.
	leaf *leaf
}

// leaf stores one key/value pair.
type leaf struct {
	key   []byte
	value []byte
}

// Tree is a Merkle tree built from key/value pairs. It is safe for
// concurrent use.
type Tree struct {
	mu     sync.RWMutex
	root   *node
	leaves map[string]*leaf
}

// NewTree creates an empty Merkle tree.
func NewTree() *Tree {
	return &Tree{
		leaves: make(map[string]*leaf),
	}
}

// RootHash returns the root hash of the tree. An empty tree returns
// EmptyHash.
func (t *Tree) RootHash() Hash {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.root == nil {
		return EmptyHash
	}
	return t.root.hash
}

// Set inserts or updates a key/value pair and rebuilds the tree.
func (t *Tree) Set(key, value []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()

	k := string(key)
	t.leaves[k] = &leaf{
		key:   copyBytes(key),
		value: copyBytes(value),
	}
	t.rebuild()
}

// Get retrieves the value for a key. Returns nil, false if not found.
func (t *Tree) Get(key []byte) ([]byte, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	l, ok := t.leaves[string(key)]
	if !ok {
		return nil, false
	}
	return copyBytes(l.value), true
}

// Delete removes a key/value pair and rebuilds the tree.
func (t *Tree) Delete(key []byte) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	k := string(key)
	if _, ok := t.leaves[k]; !ok {
		return false
	}
	delete(t.leaves, k)
	t.rebuild()
	return true
}

// Keys returns all keys in sorted order.
func (t *Tree) Keys() [][]byte {
	t.mu.RLock()
	defer t.mu.RUnlock()

	keys := make([]string, 0, len(t.leaves))
	for k := range t.leaves {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([][]byte, len(keys))
	for i, k := range keys {
		out[i] = copyBytes([]byte(k))
	}
	return out
}

// Len returns the number of key/value pairs.
func (t *Tree) Len() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.leaves)
}

// Diff returns the keys that differ between this tree and another.
// A key is considered different if it exists in one tree but not the other,
// or if it exists in both but with different values.
func (t *Tree) Diff(other *Tree) [][]byte {
	t.mu.RLock()
	defer t.mu.RUnlock()
	other.mu.RLock()
	defer other.mu.RUnlock()

	diff := make([][]byte, 0)
	seen := make(map[string]bool)

	for k, l := range t.leaves {
		seen[k] = true
		ol, ok := other.leaves[k]
		if !ok || !bytes.Equal(l.value, ol.value) {
			diff = append(diff, copyBytes([]byte(k)))
		}
	}
	for k := range other.leaves {
		if !seen[k] {
			diff = append(diff, copyBytes([]byte(k)))
		}
	}
	sort.Slice(diff, func(i, j int) bool {
		return bytes.Compare(diff[i], diff[j]) < 0
	})
	return diff
}

// Snapshot returns a copy of all key/value pairs.
func (t *Tree) Snapshot() map[string][]byte {
	t.mu.RLock()
	defer t.mu.RUnlock()

	snap := make(map[string][]byte, len(t.leaves))
	for k, l := range t.leaves {
		snap[k] = copyBytes(l.value)
	}
	return snap
}

// rebuild reconstructs the Merkle tree from the current leaves.
// Caller must hold t.mu.
func (t *Tree) rebuild() {
	if len(t.leaves) == 0 {
		t.root = nil
		return
	}

	// Sort leaves by key for deterministic tree structure.
	keys := make([]string, 0, len(t.leaves))
	for k := range t.leaves {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	nodes := make([]*node, len(keys))
	for i, k := range keys {
		l := t.leaves[k]
		h := hashLeaf(l.key, l.value)
		nodes[i] = &node{hash: h, leaf: l}
	}

	// Build tree bottom-up.
	for len(nodes) > 1 {
		var next []*node
		for i := 0; i < len(nodes); i += 2 {
			if i+1 < len(nodes) {
				parent := &node{
					left:  nodes[i],
					right: nodes[i+1],
					hash:  hashPair(nodes[i].hash, nodes[i+1].hash),
				}
				next = append(next, parent)
			} else {
				// Odd node: promote it.
				next = append(next, nodes[i])
			}
		}
		nodes = next
	}

	t.root = nodes[0]
}

// hashLeaf computes the SHA-256 hash of a key/value pair.
func hashLeaf(key, value []byte) Hash {
	h := sha256.New()
	h.Write(key)
	h.Write([]byte{0})
	h.Write(value)
	var out Hash
	copy(out[:], h.Sum(nil))
	return out
}

// hashPair computes the SHA-256 hash of two child hashes.
func hashPair(left, right Hash) Hash {
	h := sha256.New()
	h.Write(left[:])
	h.Write(right[:])
	var out Hash
	copy(out[:], h.Sum(nil))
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
