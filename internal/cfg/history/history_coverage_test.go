package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestHistoryTree verifies the Tree() accessor.
func TestHistoryTree(t *testing.T) {
	h := NewTable()
	tree := h.Tree()
	if tree == nil {
		t.Fatal("Tree() returned nil")
	}
	if tree.Len() != 0 {
		t.Errorf("empty table tree should have 0 entries, got %d", tree.Len())
	}

	h.Append([32]byte{1}, time.Now(), OutcomeSuccess)
	if tree.Len() != 1 {
		t.Errorf("after append, tree should have 1 entry, got %d", tree.Len())
	}
}

// TestDecodeRecordShort verifies that short data returns a zero record.
func TestDecodeRecordShort(t *testing.T) {
	r := decodeRecord([]byte{1, 2, 3})
	if r.Outcome != 0 {
		t.Error("expected zero record for short data")
	}
}

// TestDecodeRecordValid verifies a valid decode.
func TestDecodeRecordValid(t *testing.T) {
	orig := Record{
		Hash:      [32]byte{0xAA},
		Timestamp: time.Unix(0, 1700000000000000000),
		Outcome:   OutcomeRolledBack,
	}
	encoded := encodeRecord(orig)
	decoded := decodeRecord(encoded)
	if decoded.Hash != orig.Hash {
		t.Error("hash mismatch")
	}
	if decoded.Outcome != OutcomeRolledBack {
		t.Error("outcome mismatch")
	}
}

// TestScheduleStoreCorruptData verifies error on corrupt schedule data.
func TestScheduleStoreCorruptData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sched")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	// Write corrupt data (too short for a record header).
	if err := os.WriteFile(filepath.Join(path, "schedule.dat"), []byte{1, 2, 3}, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := NewScheduleStore([]byte(path))
	if err == nil {
		t.Error("expected error for corrupt data")
	}
}

// TestScheduleStoreCorruptDataLen verifies error when data length exceeds buffer.
func TestScheduleStoreCorruptDataLen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sched")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	// Write a record header that claims large data length but truncated.
	buf := make([]byte, 29)
	buf[0] = byte(ScheduleGrant)
	// Set data length to 1000 (much more than available).
	buf[25] = 0
	buf[26] = 0
	buf[27] = 0x03
	buf[28] = 0xE8
	if err := os.WriteFile(filepath.Join(path, "schedule.dat"), buf, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := NewScheduleStore([]byte(path))
	if err == nil {
		t.Error("expected error for truncated data")
	}
}

// TestCopyBytesNil verifies nil handling.
func TestCopyBytesNil(t *testing.T) {
	if got := copyBytes(nil); got != nil {
		t.Errorf("copyBytes(nil) = %v, want nil", got)
	}
}

// TestCopyBytesEmpty verifies empty slice handling.
func TestCopyBytesEmpty(t *testing.T) {
	got := copyBytes([]byte{})
	if got == nil || len(got) != 0 {
		t.Errorf("copyBytes([]byte{}) = %v", got)
	}
}

// TestScheduleStoreNilData verifies records with nil data.
func TestScheduleStoreNilData(t *testing.T) {
	dir := t.TempDir()
	store, err := NewScheduleStore([]byte(filepath.Join(dir, "sched")))
	if err != nil {
		t.Fatal(err)
	}

	r := ScheduleRecord{
		Type:       ScheduleStart,
		FunctionID: [16]byte{1},
		Timestamp:  time.Unix(1700000000, 0),
		Data:       nil,
	}
	if err := store.Append(r); err != nil {
		t.Fatal(err)
	}

	// Reload.
	store2, err := NewScheduleStore([]byte(filepath.Join(dir, "sched")))
	if err != nil {
		t.Fatal(err)
	}
	records := store2.All()
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
}

// TestScheduleStoreLoadError verifies error on directory permission issues.
func TestScheduleStoreLoadError(t *testing.T) {
	// Create a path where the directory cannot be created.
	_, err := NewScheduleStore([]byte("/dev/null/impossible"))
	if err == nil {
		t.Error("expected error for impossible path")
	}
}

// TestScheduleStoreMultipleAppends verifies multiple appends and reload.
func TestScheduleStoreMultipleAppends(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sched")
	store, err := NewScheduleStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5; i++ {
		r := ScheduleRecord{
			Type:       ScheduleType(i % 4),
			FunctionID: [16]byte{byte(i)},
			Timestamp:  time.Unix(int64(1700000000+i), 0),
			Data:       []byte("data"),
		}
		if err := store.Append(r); err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}

	if store.Len() != 5 {
		t.Errorf("Len = %d, want 5", store.Len())
	}

	// Reload.
	store2, err := NewScheduleStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}
	if store2.Len() != 5 {
		t.Errorf("Len after reload = %d, want 5", store2.Len())
	}
}

// TestScheduleRecordDataCopy verifies data isolation in All().
func TestScheduleRecordDataCopy(t *testing.T) {
	dir := t.TempDir()
	store, err := NewScheduleStore([]byte(filepath.Join(dir, "sched")))
	if err != nil {
		t.Fatal(err)
	}

	r := ScheduleRecord{
		Type:       ScheduleResult,
		FunctionID: [16]byte{1},
		Timestamp:  time.Now(),
		Data:       []byte("original"),
	}
	if err := store.Append(r); err != nil {
		t.Fatal(err)
	}

	records := store.All()
	records[0].Data[0] = 'X'

	records2 := store.All()
	if records2[0].Data[0] == 'X' {
		t.Error("modifying returned data affected stored data")
	}
}
