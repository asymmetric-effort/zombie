package fastmap

import (
	"testing"
	"time"
)

// TestNeedsRefreshSkipsExpired verifies that NeedsRefresh skips already-expired rows.
func TestNeedsRefreshSkipsExpired(t *testing.T) {
	now := time.Now()
	tbl := NewTable(10 * time.Second)
	tbl.now = func() time.Time { return now }

	rowID := makeID(1)
	fnID := makeID(2)
	hostID := makeID(3)

	tbl.Insert(rowID, fnID, hostID, 1)

	// Advance time past the TTL so the row is expired.
	tbl.now = func() time.Time { return now.Add(20 * time.Second) }

	rows := tbl.NeedsRefresh()
	if len(rows) != 0 {
		t.Errorf("NeedsRefresh() returned %d rows, want 0 (expired rows should be skipped)", len(rows))
	}
}
