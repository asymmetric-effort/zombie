package partition

import (
	"testing"
	"time"
)

func ids(bs ...byte) [][16]byte {
	out := make([][16]byte, len(bs))
	for i, b := range bs {
		out[i] = [16]byte{b}
	}
	return out
}

// TestDetectPartition verifies partition detection.
func TestDetectPartition(t *testing.T) {
	r := NewRecovery(30 * time.Minute)

	if !r.DetectPartition(ids(1, 2), ids(3, 4)) {
		t.Error("first detection should return true")
	}
	if r.DetectPartition(ids(1, 2), ids(3, 4)) {
		t.Error("duplicate detection should return false")
	}

	active := r.ActivePartitions()
	if len(active) != 1 {
		t.Errorf("active = %d, want 1", len(active))
	}
}

// TestShouldBackOffFewerHosts verifies that the smaller side backs off.
func TestShouldBackOffFewerHosts(t *testing.T) {
	r := NewRecovery(30 * time.Minute)
	r.DetectPartition(ids(1), ids(2, 3, 4))

	if !r.ShouldBackOff(ids(2, 3, 4)) {
		t.Error("smaller side should back off")
	}
}

// TestShouldBackOffMoreHosts verifies that the larger side does not back off.
func TestShouldBackOffMoreHosts(t *testing.T) {
	r := NewRecovery(30 * time.Minute)
	r.DetectPartition(ids(1, 2, 3), ids(4))

	if r.ShouldBackOff(ids(4)) {
		t.Error("larger side should not back off")
	}
}

// TestShouldBackOffEqualTiebreaker verifies tiebreaker for equal splits.
func TestShouldBackOffEqualTiebreaker(t *testing.T) {
	r := NewRecovery(30 * time.Minute)
	r.DetectPartition(ids(1, 2), ids(3, 4))

	// The result depends on the random tiebreaker. We just verify it
	// returns a boolean without panicking and is deterministic for
	// the same partition.
	result1 := r.ShouldBackOff(ids(3, 4))
	result2 := r.ShouldBackOff(ids(3, 4))
	if result1 != result2 {
		t.Error("ShouldBackOff should be deterministic for the same partition")
	}
}

// TestShouldBackOffNoPartition verifies no back off without a partition.
func TestShouldBackOffNoPartition(t *testing.T) {
	r := NewRecovery(30 * time.Minute)
	if r.ShouldBackOff(ids(1, 2)) {
		t.Error("should not back off without partition")
	}
}

// TestIsLongPartition verifies long partition detection.
func TestIsLongPartition(t *testing.T) {
	now := time.Now()
	r := NewRecovery(30 * time.Minute)
	r.now = func() time.Time { return now }

	r.DetectPartition(ids(1), ids(2))

	if r.IsLongPartition(ids(2)) {
		t.Error("should not be long partition yet")
	}

	now = now.Add(31 * time.Minute)
	if !r.IsLongPartition(ids(2)) {
		t.Error("should be long partition after TTL")
	}
}

// TestIsLongPartitionNoMatch verifies false for unknown remote hosts.
func TestIsLongPartitionNoMatch(t *testing.T) {
	r := NewRecovery(30 * time.Minute)
	if r.IsLongPartition(ids(99)) {
		t.Error("should return false for unknown partition")
	}
}

// TestHealPartition verifies partition healing.
func TestHealPartition(t *testing.T) {
	r := NewRecovery(30 * time.Minute)
	r.DetectPartition(ids(1, 2), ids(3, 4))

	if !r.HealPartition(ids(3, 4)) {
		t.Error("HealPartition should return true")
	}

	active := r.ActivePartitions()
	if len(active) != 0 {
		t.Errorf("active = %d, want 0", len(active))
	}
}

// TestHealPartitionNotFound verifies healing a non-existent partition.
func TestHealPartitionNotFound(t *testing.T) {
	r := NewRecovery(30 * time.Minute)
	if r.HealPartition(ids(99)) {
		t.Error("HealPartition should return false for missing partition")
	}
}

// TestHostsMatch verifies order-insensitive host matching.
func TestHostsMatch(t *testing.T) {
	a := ids(1, 2, 3)
	b := ids(3, 1, 2)
	if !hostsMatch(a, b) {
		t.Error("should match regardless of order")
	}

	c := ids(1, 2, 4)
	if hostsMatch(a, c) {
		t.Error("should not match different hosts")
	}

	d := ids(1, 2)
	if hostsMatch(a, d) {
		t.Error("should not match different lengths")
	}
}
