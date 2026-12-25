package tombstone

import (
	"testing"
	"time"
)

// TestCopyBytesNilSlice verifies copyBytes returns nil for nil input.
// This is exercised via CreateManual with nil reason, then calling All().
func TestCopyBytesNilSlice(t *testing.T) {
	m := NewManager(10 * time.Minute)

	// CreateManual with nil reason: copyBytes(nil) is called.
	m.CreateManual(hostID(0xBB), nil)

	all := m.All()
	if len(all) != 1 {
		t.Fatalf("All() returned %d tombstones, want 1", len(all))
	}
	if all[0].Reason != nil {
		t.Errorf("Reason = %v, want nil", all[0].Reason)
	}
}
