package cron

import (
	"sync"
	"time"
)

// FastMapWriter abstracts writing to the zombie-cfg fast map table.
type FastMapWriter interface {
	// InsertRow inserts a new row into the fast map table.
	InsertRow(rowID, functionID, hostID [16]byte, counter uint64) error

	// TouchRow refreshes a row in the fast map table with a higher counter.
	TouchRow(rowID [16]byte, counter uint64) error

	// DeleteRow removes a row from the fast map table.
	DeleteRow(rowID [16]byte) error
}

// FastMapTracker tracks fast map table rows for replicas started by
// zombie-cron. It refreshes rows periodically to prevent TTL expiry.
type FastMapTracker struct {
	mu     sync.Mutex
	hostID [16]byte
	writer FastMapWriter
	rows   map[ClaimKey]*fastMapEntry
	now    func() time.Time
}

// fastMapEntry tracks a single fast map row.
type fastMapEntry struct {
	rowID      [16]byte
	functionID [16]byte
	counter    uint64
	lastTouch  time.Time
}

// NewFastMapTracker creates a fast map tracker.
func NewFastMapTracker(hostID [16]byte, writer FastMapWriter) *FastMapTracker {
	return &FastMapTracker{
		hostID: hostID,
		writer: writer,
		rows:   make(map[ClaimKey]*fastMapEntry),
		now:    time.Now,
	}
}

// AddRow inserts a fast map row for a started replica.
func (ft *FastMapTracker) AddRow(key ClaimKey, rowID [16]byte, functionID [16]byte) error {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	err := ft.writer.InsertRow(rowID, functionID, ft.hostID, 1)
	if err != nil {
		return err
	}

	ft.rows[key] = &fastMapEntry{
		rowID:      rowID,
		functionID: functionID,
		counter:    1,
		lastTouch:  ft.now(),
	}
	return nil
}

// RefreshRow touches a fast map row with an incremented counter.
func (ft *FastMapTracker) RefreshRow(key ClaimKey) error {
	ft.mu.Lock()
	entry, ok := ft.rows[key]
	if !ok {
		ft.mu.Unlock()
		return nil
	}
	entry.counter++
	counter := entry.counter
	rowID := entry.rowID
	entry.lastTouch = ft.now()
	ft.mu.Unlock()

	return ft.writer.TouchRow(rowID, counter)
}

// RemoveRow removes a fast map row when a replica stops.
func (ft *FastMapTracker) RemoveRow(key ClaimKey) error {
	ft.mu.Lock()
	entry, ok := ft.rows[key]
	if !ok {
		ft.mu.Unlock()
		return nil
	}
	rowID := entry.rowID
	delete(ft.rows, key)
	ft.mu.Unlock()

	return ft.writer.DeleteRow(rowID)
}

// RefreshAll refreshes all tracked fast map rows. Returns the number of
// rows successfully refreshed.
func (ft *FastMapTracker) RefreshAll() int {
	ft.mu.Lock()
	keys := make([]ClaimKey, 0, len(ft.rows))
	for k := range ft.rows {
		keys = append(keys, k)
	}
	ft.mu.Unlock()

	refreshed := 0
	for _, key := range keys {
		if err := ft.RefreshRow(key); err == nil {
			refreshed++
		}
	}
	return refreshed
}

// TrackedCount returns the number of tracked fast map rows.
func (ft *FastMapTracker) TrackedCount() int {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return len(ft.rows)
}

// GetRowID returns the row ID for a tracked claim, or false if not tracked.
func (ft *FastMapTracker) GetRowID(key ClaimKey) ([16]byte, bool) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	entry, ok := ft.rows[key]
	if !ok {
		return [16]byte{}, false
	}
	return entry.rowID, true
}
