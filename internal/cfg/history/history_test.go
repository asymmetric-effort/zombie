package history

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
)

// TestHistoryAppend verifies appending records to history.
func TestHistoryAppend(t *testing.T) {
	h := NewTable()

	ts := time.Now()
	hash := [32]byte{1, 2, 3}

	h.Append(hash, ts, OutcomeSuccess)

	if h.Len() != 1 {
		t.Errorf("Len = %d, want 1", h.Len())
	}

	records := h.All()
	if records[0].Hash != hash {
		t.Error("hash mismatch")
	}
	if records[0].Outcome != OutcomeSuccess {
		t.Error("outcome mismatch")
	}
}

// TestHistoryRootHashChanges verifies that root hash changes with records.
func TestHistoryRootHashChanges(t *testing.T) {
	h := NewTable()

	h1 := h.RootHash()
	if h1 != merkle.EmptyHash {
		t.Error("empty history should have EmptyHash")
	}

	h.Append([32]byte{1}, time.Now(), OutcomeSuccess)
	h2 := h.RootHash()
	if h2 == merkle.EmptyHash {
		t.Error("non-empty history should not have EmptyHash")
	}

	h.Append([32]byte{2}, time.Now(), OutcomeFailed)
	h3 := h.RootHash()
	if h3 == h2 {
		t.Error("root hash should change with new records")
	}
}

// TestHistoryMultipleOutcomes verifies all outcome types.
func TestHistoryMultipleOutcomes(t *testing.T) {
	h := NewTable()

	h.Append([32]byte{1}, time.Now(), OutcomeSuccess)
	h.Append([32]byte{2}, time.Now(), OutcomeFailed)
	h.Append([32]byte{3}, time.Now(), OutcomeRolledBack)

	records := h.All()
	if len(records) != 3 {
		t.Fatalf("records = %d, want 3", len(records))
	}
	if records[0].Outcome != OutcomeSuccess {
		t.Error("first should be success")
	}
	if records[1].Outcome != OutcomeFailed {
		t.Error("second should be failed")
	}
	if records[2].Outcome != OutcomeRolledBack {
		t.Error("third should be rolled back")
	}
}

// TestEncodeDecodeRecord verifies record encoding round-trip.
func TestEncodeDecodeRecord(t *testing.T) {
	r := Record{
		Hash:      [32]byte{0xAA, 0xBB},
		Timestamp: time.Unix(1700000000, 0),
		Outcome:   OutcomeFailed,
	}

	encoded := encodeRecord(r)
	decoded := decodeRecord(encoded)

	if decoded.Hash != r.Hash {
		t.Error("hash mismatch")
	}
	if !decoded.Timestamp.Equal(r.Timestamp) {
		t.Error("timestamp mismatch")
	}
	if decoded.Outcome != r.Outcome {
		t.Error("outcome mismatch")
	}
}

// TestOutcomeConflictedRoundTrip verifies that OutcomeConflicted can be
// appended, retrieved, and survives encode/decode round-tripping.
func TestOutcomeConflictedRoundTrip(t *testing.T) {
	h := NewTable()

	ts := time.Unix(1700000000, 0)
	hash := [32]byte{0xCC, 0xDD}

	h.Append(hash, ts, OutcomeConflicted)

	if h.Len() != 1 {
		t.Fatalf("Len = %d, want 1", h.Len())
	}

	records := h.All()
	if records[0].Outcome != OutcomeConflicted {
		t.Errorf("Outcome = %d, want OutcomeConflicted (%d)", records[0].Outcome, OutcomeConflicted)
	}
	if records[0].Hash != hash {
		t.Error("hash mismatch")
	}
	if !records[0].Timestamp.Equal(ts) {
		t.Error("timestamp mismatch")
	}

	// Verify encode/decode round-trip preserves OutcomeConflicted.
	encoded := encodeRecord(records[0])
	decoded := decodeRecord(encoded)
	if decoded.Outcome != OutcomeConflicted {
		t.Errorf("after round-trip: Outcome = %d, want OutcomeConflicted (%d)", decoded.Outcome, OutcomeConflicted)
	}
}

// TestScheduleStoreAppendAndReload verifies schedule record persistence.
func TestScheduleStoreAppendAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "schedules")

	store, err := NewScheduleStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}

	r := ScheduleRecord{
		Type:       ScheduleGrant,
		FunctionID: [16]byte{1},
		Timestamp:  time.Unix(1700000000, 0),
		Data:       []byte("grant-data"),
	}

	if err := store.Append(r); err != nil {
		t.Fatal(err)
	}
	if store.Len() != 1 {
		t.Errorf("Len = %d, want 1", store.Len())
	}

	// Reload from disk.
	store2, err := NewScheduleStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}
	if store2.Len() != 1 {
		t.Fatalf("Len after reload = %d, want 1", store2.Len())
	}

	records := store2.All()
	if records[0].Type != ScheduleGrant {
		t.Error("type mismatch")
	}
	if string(records[0].Data) != "grant-data" {
		t.Errorf("data = %q, want %q", records[0].Data, "grant-data")
	}
}

// TestScheduleStoreAllTypes verifies all schedule record types.
func TestScheduleStoreAllTypes(t *testing.T) {
	dir := t.TempDir()
	store, err := NewScheduleStore([]byte(filepath.Join(dir, "sched")))
	if err != nil {
		t.Fatal(err)
	}

	types := []ScheduleType{ScheduleGrant, ScheduleStart, ScheduleRetry, ScheduleResult}
	for _, st := range types {
		err := store.Append(ScheduleRecord{
			Type:       st,
			FunctionID: [16]byte{byte(st)},
			Timestamp:  time.Now(),
			Data:       []byte("data"),
		})
		if err != nil {
			t.Fatalf("failed to append type %d: %v", st, err)
		}
	}

	if store.Len() != 4 {
		t.Errorf("Len = %d, want 4", store.Len())
	}

	records := store.All()
	for i, st := range types {
		if records[i].Type != st {
			t.Errorf("records[%d].Type = %d, want %d", i, records[i].Type, st)
		}
	}
}

// TestScheduleStoreEmpty verifies empty store.
func TestScheduleStoreEmpty(t *testing.T) {
	dir := t.TempDir()
	store, err := NewScheduleStore([]byte(filepath.Join(dir, "empty")))
	if err != nil {
		t.Fatal(err)
	}

	if store.Len() != 0 {
		t.Errorf("Len = %d, want 0", store.Len())
	}

	records := store.All()
	if len(records) != 0 {
		t.Errorf("All returned %d, want 0", len(records))
	}
}
