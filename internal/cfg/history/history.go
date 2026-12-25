// Package history implements apply history tracking and schedule records for
// zombie-cfg. The apply history table lives in its own Merkle tree and records
// the hash, datetime, and outcome of each configuration apply. Schedule records
// (grants, starts, retries, results) are stored on disk and are exempt from
// all change locks.
package history

import (
	"encoding/binary"
	"sync"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
)

// Outcome describes the result of a configuration apply.
type Outcome int

const (
	// OutcomeSuccess indicates the apply succeeded.
	OutcomeSuccess Outcome = iota

	// OutcomeFailed indicates the apply failed.
	OutcomeFailed

	// OutcomeRolledBack indicates the apply was rolled back.
	OutcomeRolledBack

	// OutcomeConflicted indicates the apply conflicted with another change.
	OutcomeConflicted
)

// Record represents one entry in the apply history table.
type Record struct {
	// Hash is the version hash that was applied.
	Hash [32]byte

	// Timestamp is when the apply occurred.
	Timestamp time.Time

	// Outcome is the result of the apply.
	Outcome Outcome
}

// Table tracks apply history in a Merkle tree.
type Table struct {
	mu      sync.Mutex
	tree    *merkle.Tree
	records []Record
	seq     uint64
}

// NewTable creates a new apply history table.
func NewTable() *Table {
	return &Table{
		tree: merkle.NewTree(),
	}
}

// Append adds a record to the apply history.
func (t *Table) Append(hash [32]byte, ts time.Time, outcome Outcome) {
	t.mu.Lock()
	defer t.mu.Unlock()

	r := Record{
		Hash:      hash,
		Timestamp: ts,
		Outcome:   outcome,
	}
	t.records = append(t.records, r)

	// Store in the Merkle tree keyed by sequence number.
	t.seq++
	key := make([]byte, 8)
	binary.BigEndian.PutUint64(key, t.seq)

	value := encodeRecord(r)
	t.tree.Set(key, value)
}

// All returns all history records in order.
func (t *Table) All() []Record {
	t.mu.Lock()
	defer t.mu.Unlock()

	out := make([]Record, len(t.records))
	copy(out, t.records)
	return out
}

// Len returns the number of history records.
func (t *Table) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.records)
}

// RootHash returns the Merkle root hash of the history table.
func (t *Table) RootHash() merkle.Hash {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tree.RootHash()
}

// Tree returns the underlying Merkle tree.
func (t *Table) Tree() *merkle.Tree {
	return t.tree
}

// encodeRecord encodes a history record as bytes.
// Format: [32-byte hash][8-byte unix nano][1-byte outcome].
func encodeRecord(r Record) []byte {
	buf := make([]byte, 32+8+1)
	copy(buf[:32], r.Hash[:])
	binary.BigEndian.PutUint64(buf[32:40], uint64(r.Timestamp.UnixNano()))
	buf[40] = byte(r.Outcome)
	return buf
}

// decodeRecord decodes a history record from bytes.
func decodeRecord(data []byte) Record {
	var r Record
	if len(data) < 41 {
		return r
	}
	copy(r.Hash[:], data[:32])
	r.Timestamp = time.Unix(0, int64(binary.BigEndian.Uint64(data[32:40])))
	r.Outcome = Outcome(data[40])
	return r
}
