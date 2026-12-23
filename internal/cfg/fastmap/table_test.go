package fastmap

import (
	"testing"
	"time"
)

func makeID(b byte) [16]byte {
	var id [16]byte
	id[0] = b
	return id
}

// TestInsertAndGet verifies basic insert and retrieval.
func TestInsertAndGet(t *testing.T) {
	tbl := NewTable(10 * time.Second)

	rowID := makeID(1)
	fnID := makeID(2)
	hostID := makeID(3)

	tbl.Insert(rowID, fnID, hostID, 1)

	row := tbl.Get(rowID)
	if row == nil {
		t.Fatal("expected row, got nil")
	}
	if row.FunctionID != fnID {
		t.Errorf("FunctionID = %v, want %v", row.FunctionID, fnID)
	}
	if row.HostID != hostID {
		t.Errorf("HostID = %v, want %v", row.HostID, hostID)
	}
	if row.RefreshCounter != 1 {
		t.Errorf("RefreshCounter = %d, want 1", row.RefreshCounter)
	}
}

// TestGetMissing verifies Get returns nil for a nonexistent row.
func TestGetMissing(t *testing.T) {
	tbl := NewTable(10 * time.Second)

	if row := tbl.Get(makeID(99)); row != nil {
		t.Errorf("expected nil, got %+v", row)
	}
}

// TestTouchHigherCounter verifies that Touch with a higher counter restarts TTL.
func TestTouchHigherCounter(t *testing.T) {
	now := time.Now()
	tbl := NewTable(10 * time.Second)
	tbl.now = func() time.Time { return now }

	rowID := makeID(1)
	tbl.Insert(rowID, makeID(2), makeID(3), 1)

	// Advance time by 8 seconds (past quarter-TTL threshold).
	now = now.Add(8 * time.Second)

	ok := tbl.Touch(rowID, 5)
	if !ok {
		t.Fatal("Touch returned false for existing row")
	}

	row := tbl.Get(rowID)
	if row == nil {
		t.Fatal("row should not be nil after touch")
	}
	if row.RefreshCounter != 5 {
		t.Errorf("RefreshCounter = %d, want 5", row.RefreshCounter)
	}
	// TTL should be restarted from the advanced time.
	expectedExpiry := now.Add(10 * time.Second)
	if !row.ExpiresAt.Equal(expectedExpiry) {
		t.Errorf("ExpiresAt = %v, want %v", row.ExpiresAt, expectedExpiry)
	}
}

// TestTouchLowerCounterNoRestart verifies that Touch with a lower counter
// does not restart TTL.
func TestTouchLowerCounterNoRestart(t *testing.T) {
	now := time.Now()
	tbl := NewTable(10 * time.Second)
	tbl.now = func() time.Time { return now }

	rowID := makeID(1)
	tbl.Insert(rowID, makeID(2), makeID(3), 10)

	originalExpiry := tbl.Get(rowID).ExpiresAt

	now = now.Add(3 * time.Second)
	tbl.Touch(rowID, 5) // lower counter

	row := tbl.Get(rowID)
	if row.RefreshCounter != 10 {
		t.Errorf("RefreshCounter = %d, want 10", row.RefreshCounter)
	}
	if !row.ExpiresAt.Equal(originalExpiry) {
		t.Errorf("ExpiresAt changed on lower counter touch")
	}
}

// TestTouchMissing verifies that Touch returns false for a nonexistent row.
func TestTouchMissing(t *testing.T) {
	tbl := NewTable(10 * time.Second)
	if tbl.Touch(makeID(99), 1) {
		t.Error("Touch returned true for missing row")
	}
}

// TestExpiry verifies that expired rows are removed by Expire.
func TestExpiry(t *testing.T) {
	now := time.Now()
	tbl := NewTable(5 * time.Second)
	tbl.now = func() time.Time { return now }

	tbl.Insert(makeID(1), makeID(10), makeID(20), 1)
	tbl.Insert(makeID(2), makeID(11), makeID(21), 1)

	// Advance past TTL.
	now = now.Add(6 * time.Second)

	removed := tbl.Expire()
	if removed != 2 {
		t.Errorf("Expire removed %d, want 2", removed)
	}
	if tbl.Len() != 0 {
		t.Errorf("Len = %d, want 0", tbl.Len())
	}
}

// TestGetExpiredRow verifies that Get returns nil for an expired row.
func TestGetExpiredRow(t *testing.T) {
	now := time.Now()
	tbl := NewTable(5 * time.Second)
	tbl.now = func() time.Time { return now }

	rowID := makeID(1)
	tbl.Insert(rowID, makeID(2), makeID(3), 1)

	now = now.Add(6 * time.Second)

	if row := tbl.Get(rowID); row != nil {
		t.Error("expected nil for expired row")
	}
}

// TestQuarterTTLRefresh verifies NeedsRefresh returns rows within one quarter
// of their TTL remaining.
func TestQuarterTTLRefresh(t *testing.T) {
	now := time.Now()
	ttl := 20 * time.Second
	tbl := NewTable(ttl)
	tbl.now = func() time.Time { return now }

	// Row that will need refresh (insert, then advance past 3/4 of TTL).
	tbl.Insert(makeID(1), makeID(10), makeID(20), 1)
	// Row that won't need refresh (inserted later).
	tbl.Insert(makeID(2), makeID(11), makeID(21), 1)

	// Advance by 16 seconds: row has 4s left of 20s TTL (< quarter = 5s).
	now = now.Add(16 * time.Second)

	// Insert a fresh row at the new time.
	tbl.Insert(makeID(3), makeID(12), makeID(22), 1)

	needs := tbl.NeedsRefresh()
	// Rows 1 and 2 have 4s remaining (< 5s quarter). Row 3 is fresh.
	found := make(map[byte]bool)
	for _, r := range needs {
		found[r.RowID[0]] = true
	}
	if !found[1] {
		t.Error("row 1 should need refresh")
	}
	if !found[2] {
		t.Error("row 2 should need refresh")
	}
	if found[3] {
		t.Error("row 3 should not need refresh")
	}
}

// TestAll verifies All returns only non-expired rows.
func TestAll(t *testing.T) {
	now := time.Now()
	tbl := NewTable(10 * time.Second)
	tbl.now = func() time.Time { return now }

	tbl.Insert(makeID(1), makeID(10), makeID(20), 1)
	tbl.Insert(makeID(2), makeID(11), makeID(21), 1)

	now = now.Add(11 * time.Second)
	tbl.Insert(makeID(3), makeID(12), makeID(22), 1)

	all := tbl.All()
	if len(all) != 1 {
		t.Fatalf("All returned %d rows, want 1", len(all))
	}
	if all[0].RowID[0] != 3 {
		t.Errorf("unexpected row ID %d", all[0].RowID[0])
	}
}

// TestDelete verifies that Delete removes a row.
func TestDelete(t *testing.T) {
	tbl := NewTable(10 * time.Second)
	rowID := makeID(1)
	tbl.Insert(rowID, makeID(2), makeID(3), 1)

	if !tbl.Delete(rowID) {
		t.Error("Delete returned false for existing row")
	}
	if tbl.Delete(rowID) {
		t.Error("Delete returned true for already-deleted row")
	}
	if tbl.Get(rowID) != nil {
		t.Error("Get returned non-nil after Delete")
	}
}

// TestLen verifies the row count.
func TestLen(t *testing.T) {
	tbl := NewTable(10 * time.Second)

	if tbl.Len() != 0 {
		t.Errorf("Len = %d, want 0", tbl.Len())
	}

	tbl.Insert(makeID(1), makeID(10), makeID(20), 1)
	tbl.Insert(makeID(2), makeID(11), makeID(21), 1)

	if tbl.Len() != 2 {
		t.Errorf("Len = %d, want 2", tbl.Len())
	}
}
