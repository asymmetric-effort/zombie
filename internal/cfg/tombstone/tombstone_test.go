package tombstone

import (
	"testing"
	"time"
)

func hostID(b byte) [16]byte {
	return [16]byte{b}
}

// TestCreateAutomaticBeforeTTL verifies that a host is not tombstoned before
// the TTL expires.
func TestCreateAutomaticBeforeTTL(t *testing.T) {
	now := time.Now()
	m := NewManager(10 * time.Minute)
	m.now = func() time.Time { return now }

	offlineSince := now.Add(-5 * time.Minute)
	if m.CreateAutomatic(hostID(1), offlineSince) {
		t.Error("should not create tombstone before TTL")
	}
}

// TestCreateAutomaticAfterTTL verifies automatic tombstone creation.
func TestCreateAutomaticAfterTTL(t *testing.T) {
	now := time.Now()
	m := NewManager(10 * time.Minute)
	m.now = func() time.Time { return now }

	offlineSince := now.Add(-15 * time.Minute)
	if !m.CreateAutomatic(hostID(1), offlineSince) {
		t.Error("should create tombstone after TTL")
	}

	if !m.IsTombstoned(hostID(1)) {
		t.Error("host should be tombstoned")
	}
	if m.Count() != 1 {
		t.Errorf("Count = %d, want 1", m.Count())
	}
}

// TestCreateAutomaticDuplicate verifies that duplicate tombstones are not
// created.
func TestCreateAutomaticDuplicate(t *testing.T) {
	now := time.Now()
	m := NewManager(10 * time.Minute)
	m.now = func() time.Time { return now }

	offlineSince := now.Add(-15 * time.Minute)
	m.CreateAutomatic(hostID(1), offlineSince)
	if m.CreateAutomatic(hostID(1), offlineSince) {
		t.Error("should not create duplicate tombstone")
	}
}

// TestCreateManual verifies manual tombstone creation.
func TestCreateManual(t *testing.T) {
	m := NewManager(10 * time.Minute)
	m.CreateManual(hostID(1), []byte("decommissioned"))

	ts := m.Get(hostID(1))
	if ts == nil {
		t.Fatal("expected tombstone")
	}
	if !ts.Manual {
		t.Error("expected manual tombstone")
	}
	if string(ts.Reason) != "decommissioned" {
		t.Errorf("Reason = %q, want %q", ts.Reason, "decommissioned")
	}
}

// TestHostReturned verifies the returned flow.
func TestHostReturned(t *testing.T) {
	now := time.Now()
	m := NewManager(10 * time.Minute)
	m.now = func() time.Time { return now }

	m.CreateManual(hostID(1), []byte("test"))

	if !m.HostReturned(hostID(1)) {
		t.Error("HostReturned should return true")
	}

	ts := m.Get(hostID(1))
	if ts.State != StatePendingClear {
		t.Errorf("State = %d, want StatePendingClear", ts.State)
	}
}

// TestHostReturnedNotTombstoned verifies HostReturned for non-tombstoned host.
func TestHostReturnedNotTombstoned(t *testing.T) {
	m := NewManager(10 * time.Minute)
	if m.HostReturned(hostID(99)) {
		t.Error("HostReturned should return false for non-tombstoned host")
	}
}

// TestClearTombstone verifies tombstone clearing.
func TestClearTombstone(t *testing.T) {
	m := NewManager(10 * time.Minute)
	m.CreateManual(hostID(1), []byte("test"))

	if !m.ClearTombstone(hostID(1)) {
		t.Error("ClearTombstone should return true")
	}

	if m.IsTombstoned(hostID(1)) {
		t.Error("host should not be tombstoned after clear")
	}
	if m.Count() != 0 {
		t.Errorf("Count = %d, want 0", m.Count())
	}
}

// TestClearTombstoneMissing verifies clearing a non-existent tombstone.
func TestClearTombstoneMissing(t *testing.T) {
	m := NewManager(10 * time.Minute)
	if m.ClearTombstone(hostID(99)) {
		t.Error("ClearTombstone should return false for missing tombstone")
	}
}

// TestGetMissing verifies Get returns nil for non-tombstoned hosts.
func TestGetMissing(t *testing.T) {
	m := NewManager(10 * time.Minute)
	if m.Get(hostID(99)) != nil {
		t.Error("Get should return nil for non-tombstoned host")
	}
}

// TestAll verifies listing all tombstones.
func TestAll(t *testing.T) {
	m := NewManager(10 * time.Minute)
	m.CreateManual(hostID(1), []byte("a"))
	m.CreateManual(hostID(2), []byte("b"))

	all := m.All()
	if len(all) != 2 {
		t.Errorf("All returned %d, want 2", len(all))
	}
}
