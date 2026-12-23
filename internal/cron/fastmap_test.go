package cron

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// mockFastMapWriter implements FastMapWriter for testing.
type mockFastMapWriter struct {
	mu        sync.Mutex
	rows      map[[16]byte]uint64
	deleted   map[[16]byte]bool
	insertErr error
	touchErr  error
	deleteErr error
}

func newMockFastMapWriter() *mockFastMapWriter {
	return &mockFastMapWriter{
		rows:    make(map[[16]byte]uint64),
		deleted: make(map[[16]byte]bool),
	}
}

func (m *mockFastMapWriter) InsertRow(rowID, _ [16]byte, _ [16]byte, counter uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.insertErr != nil {
		return m.insertErr
	}
	m.rows[rowID] = counter
	return nil
}

func (m *mockFastMapWriter) TouchRow(rowID [16]byte, counter uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.touchErr != nil {
		return m.touchErr
	}
	m.rows[rowID] = counter
	return nil
}

func (m *mockFastMapWriter) DeleteRow(rowID [16]byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.deleteErr != nil {
		return m.deleteErr
	}
	m.deleted[rowID] = true
	delete(m.rows, rowID)
	return nil
}

// TestFastMapTrackerAddAndRefresh verifies adding and refreshing rows.
func TestFastMapTrackerAddAndRefresh(t *testing.T) {
	writer := newMockFastMapWriter()
	ft := NewFastMapTracker(makeID(10), writer)

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}
	rowID := makeID(100)

	if err := ft.AddRow(key, rowID, makeID(1)); err != nil {
		t.Fatalf("AddRow error: %v", err)
	}

	if ft.TrackedCount() != 1 {
		t.Errorf("tracked count = %d, want 1", ft.TrackedCount())
	}

	gotRowID, ok := ft.GetRowID(key)
	if !ok {
		t.Fatal("expected row to be tracked")
	}
	if gotRowID != rowID {
		t.Errorf("rowID = %v, want %v", gotRowID, rowID)
	}

	// Refresh.
	if err := ft.RefreshRow(key); err != nil {
		t.Fatalf("RefreshRow error: %v", err)
	}

	writer.mu.Lock()
	counter := writer.rows[rowID]
	writer.mu.Unlock()
	if counter != 2 {
		t.Errorf("counter = %d, want 2", counter)
	}
}

// TestFastMapTrackerRemoveRow verifies removing a row.
func TestFastMapTrackerRemoveRow(t *testing.T) {
	writer := newMockFastMapWriter()
	ft := NewFastMapTracker(makeID(10), writer)

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}
	rowID := makeID(100)

	_ = ft.AddRow(key, rowID, makeID(1))
	if err := ft.RemoveRow(key); err != nil {
		t.Fatalf("RemoveRow error: %v", err)
	}

	if ft.TrackedCount() != 0 {
		t.Errorf("tracked count = %d, want 0", ft.TrackedCount())
	}

	writer.mu.Lock()
	deleted := writer.deleted[rowID]
	writer.mu.Unlock()
	if !deleted {
		t.Error("row should have been deleted from writer")
	}
}

// TestFastMapTrackerRefreshAll verifies refreshing all tracked rows.
func TestFastMapTrackerRefreshAll(t *testing.T) {
	writer := newMockFastMapWriter()
	ft := NewFastMapTracker(makeID(10), writer)

	for i := byte(1); i <= 3; i++ {
		key := ClaimKey{FunctionID: makeID(i), ScheduledTime: time.Now()}
		_ = ft.AddRow(key, makeID(100+i), makeID(i))
	}

	refreshed := ft.RefreshAll()
	if refreshed != 3 {
		t.Errorf("refreshed = %d, want 3", refreshed)
	}
}

// TestFastMapTrackerInsertError verifies error handling on insert.
func TestFastMapTrackerInsertError(t *testing.T) {
	writer := newMockFastMapWriter()
	writer.insertErr = errors.New("write failed")
	ft := NewFastMapTracker(makeID(10), writer)

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}
	err := ft.AddRow(key, makeID(100), makeID(1))
	if err == nil {
		t.Error("expected error from insert")
	}
}

// TestFastMapTrackerRefreshNonexistent verifies refreshing a nonexistent key.
func TestFastMapTrackerRefreshNonexistent(t *testing.T) {
	writer := newMockFastMapWriter()
	ft := NewFastMapTracker(makeID(10), writer)

	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	if err := ft.RefreshRow(key); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestFastMapTrackerRemoveNonexistent verifies removing a nonexistent key.
func TestFastMapTrackerRemoveNonexistent(t *testing.T) {
	writer := newMockFastMapWriter()
	ft := NewFastMapTracker(makeID(10), writer)

	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	if err := ft.RemoveRow(key); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestFastMapTrackerGetRowIDMissing verifies GetRowID for missing key.
func TestFastMapTrackerGetRowIDMissing(t *testing.T) {
	writer := newMockFastMapWriter()
	ft := NewFastMapTracker(makeID(10), writer)

	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	_, ok := ft.GetRowID(key)
	if ok {
		t.Error("expected ok=false for missing key")
	}
}
