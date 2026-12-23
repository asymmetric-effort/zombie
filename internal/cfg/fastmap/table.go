// Package fastmap implements an in-memory fast map table for zombie-cfg.
//
// The fast map table tracks function-to-host assignments with automatic
// TTL-based expiry. Each row is keyed by a row ID and contains a function ID,
// host ID, refresh counter, and TTL expiry time. Touching a row with a higher
// refresh counter restarts the TTL.
package fastmap

import (
	"sync"
	"time"
)

// Row represents a single entry in the fast map table.
type Row struct {
	// RowID uniquely identifies this row.
	RowID [16]byte

	// FunctionID identifies the function this row tracks.
	FunctionID [16]byte

	// HostID identifies the host running the function.
	HostID [16]byte

	// RefreshCounter is incremented on each heartbeat.
	RefreshCounter uint64

	// ExpiresAt is the time at which this row expires.
	ExpiresAt time.Time
}

// Table is an in-memory fast map table with TTL-based row expiry.
type Table struct {
	mu   sync.Mutex
	rows map[[16]byte]*Row
	ttl  time.Duration
	now  func() time.Time
}

// NewTable creates a new fast map table with the given default TTL.
func NewTable(ttl time.Duration) *Table {
	return &Table{
		rows: make(map[[16]byte]*Row),
		ttl:  ttl,
		now:  time.Now,
	}
}

// Insert adds a new row to the table. If a row with the same ID already
// exists it is overwritten. The row's TTL is set from the table default.
func (t *Table) Insert(rowID, functionID, hostID [16]byte, counter uint64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.rows[rowID] = &Row{
		RowID:          rowID,
		FunctionID:     functionID,
		HostID:         hostID,
		RefreshCounter: counter,
		ExpiresAt:      t.now().Add(t.ttl),
	}
}

// Touch updates the refresh counter of an existing row. If the new counter
// is higher than the current one the TTL is restarted. Returns false if the
// row does not exist.
func (t *Table) Touch(rowID [16]byte, counter uint64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	row, ok := t.rows[rowID]
	if !ok {
		return false
	}
	if counter > row.RefreshCounter {
		row.RefreshCounter = counter
		row.ExpiresAt = t.now().Add(t.ttl)
	}
	return true
}

// Get returns the row with the given ID, or nil if it does not exist or
// has expired. Expired rows are removed on access.
func (t *Table) Get(rowID [16]byte) *Row {
	t.mu.Lock()
	defer t.mu.Unlock()

	row, ok := t.rows[rowID]
	if !ok {
		return nil
	}
	if t.now().After(row.ExpiresAt) {
		delete(t.rows, rowID)
		return nil
	}
	// Return a copy to prevent mutation.
	cp := *row
	return &cp
}

// Expire removes all rows whose TTL has passed.
func (t *Table) Expire() int {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	removed := 0
	for id, row := range t.rows {
		if now.After(row.ExpiresAt) {
			delete(t.rows, id)
			removed++
		}
	}
	return removed
}

// Len returns the number of rows currently in the table, including expired
// rows that have not yet been reaped.
func (t *Table) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.rows)
}

// All returns a snapshot of all non-expired rows.
func (t *Table) All() []Row {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	out := make([]Row, 0, len(t.rows))
	for _, row := range t.rows {
		if !now.After(row.ExpiresAt) {
			out = append(out, *row)
		}
	}
	return out
}

// NeedsRefresh returns rows whose remaining TTL is less than one quarter of
// the table TTL. These rows should be refreshed soon.
func (t *Table) NeedsRefresh() []Row {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := t.now()
	quarter := t.ttl / 4
	threshold := now.Add(quarter)
	out := make([]Row, 0)
	for _, row := range t.rows {
		if now.After(row.ExpiresAt) {
			continue
		}
		// Row expires before threshold: needs refresh.
		if row.ExpiresAt.Before(threshold) {
			out = append(out, *row)
		}
	}
	return out
}

// Delete removes a row by ID. Returns true if the row existed.
func (t *Table) Delete(rowID [16]byte) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	_, ok := t.rows[rowID]
	if ok {
		delete(t.rows, rowID)
	}
	return ok
}
