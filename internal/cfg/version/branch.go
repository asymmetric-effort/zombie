package version

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"sync"
	"time"
)

var (
	// ErrBranchLocked is returned when attempting to modify a locked branch.
	ErrBranchLocked = errors.New("branch is locked")

	// ErrConflict is returned when a merge conflict cannot be automatically
	// resolved.
	ErrConflict = errors.New("merge conflict")
)

// Branch represents a configuration branch forked from main.
type Branch struct {
	mu sync.Mutex

	// Name identifies this branch.
	Name []byte

	// ParentHash is the version this branch was forked from.
	ParentHash Hash

	// Number is a random number assigned at creation for merge ordering.
	// Concurrent branches merge by ascending number order; a lower number
	// wins conflicts.
	Number uint64

	// Entries holds uncommitted key/value changes on this branch.
	Entries map[string][]byte

	// Locked indicates whether this branch has been finalised as a version.
	Locked bool

	// CreatedAt is when this branch was created.
	CreatedAt time.Time
}

// NewBranch creates a new branch from the given parent version.
func NewBranch(name []byte, parentHash Hash) *Branch {
	return &Branch{
		Name:       copyBytes(name),
		ParentHash: parentHash,
		Number:     randomUint64(),
		Entries:    make(map[string][]byte),
		CreatedAt:  time.Now(),
	}
}

// Set stores a key/value pair on the branch. Returns ErrBranchLocked if the
// branch has been locked.
func (b *Branch) Set(key, value []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.Locked {
		return ErrBranchLocked
	}
	b.Entries[string(key)] = copyBytes(value)
	return nil
}

// Lock finalises the branch so no further changes can be made.
func (b *Branch) Lock() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Locked = true
}

// IsLocked reports whether the branch has been locked.
func (b *Branch) IsLocked() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Locked
}

// MergeResult holds the outcome of merging branches.
type MergeResult struct {
	// Merged is the combined key/value set after merge.
	Merged map[string][]byte

	// RolledBack lists branches whose conflicting keys were rolled back.
	RolledBack [][]byte
}

// MergeBranches merges multiple locked branches into a single set of changes.
// Branches are ordered by their random Number. If two branches set the same
// key, the branch with the lower Number wins and the later branch's key is
// rolled back (omitted from the result).
//
// All branches must be locked. The base entries represent the current main
// state before the branches were created.
func MergeBranches(base map[string][]byte, branches []*Branch) (*MergeResult, error) {
	// Sort by branch number.
	sorted := make([]*Branch, len(branches))
	copy(sorted, branches)
	sortBranches(sorted)

	merged := make(map[string][]byte, len(base))
	for k, v := range base {
		merged[k] = copyBytes(v)
	}

	claimed := make(map[string]string) // key -> branch name that claimed it
	var rolledBack [][]byte

	for _, br := range sorted {
		br.mu.Lock()
		if !br.Locked {
			br.mu.Unlock()
			return nil, ErrBranchLocked
		}

		conflict := false
		for k, v := range br.Entries {
			if owner, taken := claimed[k]; taken {
				// Conflict: this branch loses because it has a higher number.
				_ = owner
				conflict = true
				continue
			}
			claimed[k] = string(copyBytes(br.Name))
			merged[k] = copyBytes(v)
		}
		if conflict {
			rolledBack = append(rolledBack, copyBytes(br.Name))
		}
		br.mu.Unlock()
	}

	return &MergeResult{
		Merged:     merged,
		RolledBack: rolledBack,
	}, nil
}

// sortBranches sorts branches by Number ascending.
func sortBranches(branches []*Branch) {
	// Simple insertion sort; branch count is expected to be small.
	for i := 1; i < len(branches); i++ {
		for j := i; j > 0 && branches[j].Number < branches[j-1].Number; j-- {
			branches[j], branches[j-1] = branches[j-1], branches[j]
		}
	}
}

// randomUint64 returns a cryptographically random uint64.
func randomUint64() uint64 {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return binary.BigEndian.Uint64(buf[:])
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
