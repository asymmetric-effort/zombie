package cron

import (
	"testing"
	"time"
)

// TestRankHostsDeterministic verifies that the same inputs always produce the
// same ranking on every call.
func TestRankHostsDeterministic(t *testing.T) {
	fnID := makeID(1)
	scheduled := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	hosts := [][16]byte{makeID(10), makeID(20), makeID(30)}

	rank1 := RankHosts(fnID, scheduled, hosts)
	rank2 := RankHosts(fnID, scheduled, hosts)

	if len(rank1) != len(rank2) {
		t.Fatalf("rankings have different lengths: %d vs %d", len(rank1), len(rank2))
	}
	for i := range rank1 {
		if rank1[i].HostID != rank2[i].HostID {
			t.Errorf("rank %d differs: %v vs %v", i, rank1[i].HostID, rank2[i].HostID)
		}
		if rank1[i].Score != rank2[i].Score {
			t.Errorf("score %d differs", i)
		}
	}
}

// TestRankHostsDifferentTimes verifies that different scheduled times produce
// different rankings.
func TestRankHostsDifferentTimes(t *testing.T) {
	fnID := makeID(1)
	hosts := [][16]byte{makeID(10), makeID(20), makeID(30), makeID(40), makeID(50)}

	t1 := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 6, 15, 13, 0, 0, 0, time.UTC)

	rank1 := RankHosts(fnID, t1, hosts)
	rank2 := RankHosts(fnID, t2, hosts)

	// With enough hosts, different times should produce different orders.
	// (Statistically nearly certain with 5 hosts.)
	same := true
	for i := range rank1 {
		if rank1[i].HostID != rank2[i].HostID {
			same = false
			break
		}
	}
	if same {
		t.Error("different times produced identical rankings (statistically unlikely)")
	}
}

// TestRankHostsEmpty verifies that empty input returns nil.
func TestRankHostsEmpty(t *testing.T) {
	fnID := makeID(1)
	scheduled := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	result := RankHosts(fnID, scheduled, nil)
	if result != nil {
		t.Errorf("expected nil, got %v", result)
	}
}

// TestRankHostsSingleHost verifies single host ranking.
func TestRankHostsSingleHost(t *testing.T) {
	fnID := makeID(1)
	scheduled := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	hosts := [][16]byte{makeID(10)}

	result := RankHosts(fnID, scheduled, hosts)
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	if result[0].HostID != makeID(10) {
		t.Errorf("host = %v, want %v", result[0].HostID, makeID(10))
	}
}

// TestFirstHost verifies the FirstHost helper.
func TestFirstHost(t *testing.T) {
	fnID := makeID(1)
	scheduled := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	hosts := [][16]byte{makeID(10), makeID(20)}

	first, ok := FirstHost(fnID, scheduled, hosts)
	if !ok {
		t.Fatal("expected ok=true")
	}

	ranked := RankHosts(fnID, scheduled, hosts)
	if first != ranked[0].HostID {
		t.Errorf("FirstHost = %v, want %v", first, ranked[0].HostID)
	}
}

// TestFirstHostEmpty verifies FirstHost with empty input.
func TestFirstHostEmpty(t *testing.T) {
	fnID := makeID(1)
	scheduled := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	_, ok := FirstHost(fnID, scheduled, nil)
	if ok {
		t.Error("expected ok=false for empty hosts")
	}
}

// TestHostRank verifies the HostRank helper.
func TestHostRank(t *testing.T) {
	fnID := makeID(1)
	scheduled := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	hosts := [][16]byte{makeID(10), makeID(20), makeID(30)}

	ranked := RankHosts(fnID, scheduled, hosts)
	for i, h := range ranked {
		rank := HostRank(fnID, scheduled, hosts, h.HostID)
		if rank != i {
			t.Errorf("HostRank(%v) = %d, want %d", h.HostID, rank, i)
		}
	}
}

// TestHostRankMissing verifies HostRank for a host not in the list.
func TestHostRankMissing(t *testing.T) {
	fnID := makeID(1)
	scheduled := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	hosts := [][16]byte{makeID(10), makeID(20)}

	rank := HostRank(fnID, scheduled, hosts, makeID(99))
	if rank != -1 {
		t.Errorf("expected -1, got %d", rank)
	}
}

// TestRankHostsMinuteTruncation verifies that times within the same minute
// produce the same ranking.
func TestRankHostsMinuteTruncation(t *testing.T) {
	fnID := makeID(1)
	hosts := [][16]byte{makeID(10), makeID(20), makeID(30)}

	t1 := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 6, 15, 12, 0, 45, 0, time.UTC)

	rank1 := RankHosts(fnID, t1, hosts)
	rank2 := RankHosts(fnID, t2, hosts)

	for i := range rank1 {
		if rank1[i].HostID != rank2[i].HostID {
			t.Errorf("minute truncation: rank %d differs", i)
		}
	}
}

// TestCompareBytesEqual verifies compareBytes with equal slices.
func TestCompareBytesEqual(t *testing.T) {
	a := []byte{1, 2, 3}
	b := []byte{1, 2, 3}
	if compareBytes(a, b) != 0 {
		t.Error("expected 0 for equal slices")
	}
}

// TestCompareBytesLess verifies compareBytes with a < b.
func TestCompareBytesLess(t *testing.T) {
	a := []byte{1, 2, 3}
	b := []byte{1, 2, 4}
	if compareBytes(a, b) != -1 {
		t.Error("expected -1 for a < b")
	}
}

// TestCompareBytesGreater verifies compareBytes with a > b.
func TestCompareBytesGreater(t *testing.T) {
	a := []byte{1, 2, 4}
	b := []byte{1, 2, 3}
	if compareBytes(a, b) != 1 {
		t.Error("expected 1 for a > b")
	}
}

// TestCompareBytesLengthDifference verifies compareBytes with different lengths.
func TestCompareBytesLengthDifference(t *testing.T) {
	a := []byte{1, 2}
	b := []byte{1, 2, 3}
	if compareBytes(a, b) != -1 {
		t.Error("expected -1 for shorter a")
	}
	if compareBytes(b, a) != 1 {
		t.Error("expected 1 for longer a")
	}
}
