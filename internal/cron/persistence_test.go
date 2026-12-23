package cron

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestPersistenceStoreGrantRoundTrip verifies writing and reading grant records.
func TestPersistenceStoreGrantRoundTrip(t *testing.T) {
	dir := t.TempDir()

	ps, err := NewPersistenceStore([]byte(dir))
	if err != nil {
		t.Fatalf("NewPersistenceStore error: %v", err)
	}

	now := time.Now().Truncate(time.Nanosecond)
	grant := GrantRecord{
		FunctionID:    makeID(1),
		ScheduledTime: now,
		HolderID:      makeID(10),
		GranterID:     makeID(20),
		GrantedAt:     now,
		ExpiresAt:     now.Add(30 * time.Second),
		State:         ClaimStateGranted,
	}

	if err := ps.AppendGrant(grant); err != nil {
		t.Fatalf("AppendGrant error: %v", err)
	}

	if ps.GrantCount() != 1 {
		t.Fatalf("grant count = %d, want 1", ps.GrantCount())
	}

	// Re-open and verify persistence.
	ps2, err := NewPersistenceStore([]byte(dir))
	if err != nil {
		t.Fatalf("re-open error: %v", err)
	}

	grants := ps2.AllGrants()
	if len(grants) != 1 {
		t.Fatalf("persisted grants = %d, want 1", len(grants))
	}

	g := grants[0]
	if g.FunctionID != grant.FunctionID {
		t.Errorf("FunctionID mismatch")
	}
	if g.HolderID != grant.HolderID {
		t.Errorf("HolderID mismatch")
	}
	if g.GranterID != grant.GranterID {
		t.Errorf("GranterID mismatch")
	}
	if g.State != grant.State {
		t.Errorf("State = %d, want %d", g.State, grant.State)
	}
}

// TestPersistenceStoreInvocationRoundTrip verifies writing and reading
// invocation records.
func TestPersistenceStoreInvocationRoundTrip(t *testing.T) {
	dir := t.TempDir()

	ps, err := NewPersistenceStore([]byte(dir))
	if err != nil {
		t.Fatalf("NewPersistenceStore error: %v", err)
	}

	now := time.Now().Truncate(time.Nanosecond)
	inv := InvocationRecord{
		FunctionID:    makeID(2),
		ScheduledTime: now,
		HolderID:      makeID(10),
		State:         ClaimStateStarted,
		RetryNumber:   1,
		ExitCode:      0,
		RecordedAt:    now,
	}

	if err := ps.AppendInvocation(inv); err != nil {
		t.Fatalf("AppendInvocation error: %v", err)
	}

	if ps.InvocationCount() != 1 {
		t.Fatalf("invocation count = %d, want 1", ps.InvocationCount())
	}

	// Re-open and verify.
	ps2, err := NewPersistenceStore([]byte(dir))
	if err != nil {
		t.Fatalf("re-open error: %v", err)
	}

	invocations := ps2.AllInvocations()
	if len(invocations) != 1 {
		t.Fatalf("persisted invocations = %d, want 1", len(invocations))
	}

	got := invocations[0]
	if got.FunctionID != inv.FunctionID {
		t.Errorf("FunctionID mismatch")
	}
	if got.HolderID != inv.HolderID {
		t.Errorf("HolderID mismatch")
	}
	if got.State != inv.State {
		t.Errorf("State = %d, want %d", got.State, inv.State)
	}
	if got.RetryNumber != inv.RetryNumber {
		t.Errorf("RetryNumber = %d, want %d", got.RetryNumber, inv.RetryNumber)
	}
}

// TestPersistenceStoreMultipleGrants verifies multiple grant records.
func TestPersistenceStoreMultipleGrants(t *testing.T) {
	dir := t.TempDir()

	ps, err := NewPersistenceStore([]byte(dir))
	if err != nil {
		t.Fatalf("NewPersistenceStore error: %v", err)
	}

	now := time.Now().Truncate(time.Nanosecond)
	for i := byte(1); i <= 5; i++ {
		grant := GrantRecord{
			FunctionID:    makeID(i),
			ScheduledTime: now,
			HolderID:      makeID(10),
			GranterID:     makeID(20 + i),
			GrantedAt:     now,
			ExpiresAt:     now.Add(30 * time.Second),
			State:         ClaimStateGranted,
		}
		if err := ps.AppendGrant(grant); err != nil {
			t.Fatalf("AppendGrant(%d) error: %v", i, err)
		}
	}

	if ps.GrantCount() != 5 {
		t.Errorf("grant count = %d, want 5", ps.GrantCount())
	}

	// Re-open and verify.
	ps2, err := NewPersistenceStore([]byte(dir))
	if err != nil {
		t.Fatalf("re-open error: %v", err)
	}
	if ps2.GrantCount() != 5 {
		t.Errorf("persisted grant count = %d, want 5", ps2.GrantCount())
	}
}

// TestPersistenceStoreEmptyDir verifies initialization with empty directory.
func TestPersistenceStoreEmptyDir(t *testing.T) {
	dir := t.TempDir()

	ps, err := NewPersistenceStore([]byte(dir))
	if err != nil {
		t.Fatalf("NewPersistenceStore error: %v", err)
	}

	if ps.GrantCount() != 0 {
		t.Errorf("grant count = %d, want 0", ps.GrantCount())
	}
	if ps.InvocationCount() != 0 {
		t.Errorf("invocation count = %d, want 0", ps.InvocationCount())
	}
}

// TestPersistenceStoreCorruptGrants verifies error on corrupt grant data.
func TestPersistenceStoreCorruptGrants(t *testing.T) {
	dir := t.TempDir()

	// Write corrupt data.
	if err := os.WriteFile(filepath.Join(dir, "grants.dat"), []byte("corrupt"), 0o600); err != nil {
		t.Fatalf("write error: %v", err)
	}

	_, err := NewPersistenceStore([]byte(dir))
	if err == nil {
		t.Error("expected error for corrupt data")
	}
}

// TestPersistenceStoreCorruptInvocations verifies error on corrupt invocation data.
func TestPersistenceStoreCorruptInvocations(t *testing.T) {
	dir := t.TempDir()

	// Write corrupt data.
	if err := os.WriteFile(filepath.Join(dir, "invocations.dat"), []byte("corrupt"), 0o600); err != nil {
		t.Fatalf("write error: %v", err)
	}

	_, err := NewPersistenceStore([]byte(dir))
	if err == nil {
		t.Error("expected error for corrupt data")
	}
}

// TestGrantRecordEncodeDecode verifies the grant record encoding.
func TestGrantRecordEncodeDecode(t *testing.T) {
	now := time.Now().Truncate(time.Nanosecond)
	original := GrantRecord{
		FunctionID:    makeID(1),
		ScheduledTime: now,
		HolderID:      makeID(10),
		GranterID:     makeID(20),
		GrantedAt:     now,
		ExpiresAt:     now.Add(30 * time.Second),
		State:         ClaimStateGranted,
	}

	encoded := encodeGrantRecord(original)
	if len(encoded) != grantRecordSize {
		t.Fatalf("encoded size = %d, want %d", len(encoded), grantRecordSize)
	}

	decoded, rest, err := decodeGrantRecord(encoded)
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(rest) != 0 {
		t.Errorf("rest length = %d, want 0", len(rest))
	}
	if decoded.FunctionID != original.FunctionID {
		t.Error("FunctionID mismatch")
	}
	if decoded.State != original.State {
		t.Error("State mismatch")
	}
}

// TestInvocationRecordEncodeDecode verifies the invocation record encoding.
func TestInvocationRecordEncodeDecode(t *testing.T) {
	now := time.Now().Truncate(time.Nanosecond)
	original := InvocationRecord{
		FunctionID:    makeID(2),
		ScheduledTime: now,
		HolderID:      makeID(10),
		State:         ClaimStateComplete,
		RetryNumber:   2,
		ExitCode:      0,
		RecordedAt:    now,
	}

	encoded := encodeInvocationRecord(original)
	if len(encoded) != invocationRecordSize {
		t.Fatalf("encoded size = %d, want %d", len(encoded), invocationRecordSize)
	}

	decoded, rest, err := decodeInvocationRecord(encoded)
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if len(rest) != 0 {
		t.Errorf("rest length = %d, want 0", len(rest))
	}
	if decoded.FunctionID != original.FunctionID {
		t.Error("FunctionID mismatch")
	}
	if decoded.RetryNumber != original.RetryNumber {
		t.Errorf("RetryNumber = %d, want %d", decoded.RetryNumber, original.RetryNumber)
	}
}

// TestDecodeGrantRecordTooShort verifies error on short data.
func TestDecodeGrantRecordTooShort(t *testing.T) {
	_, _, err := decodeGrantRecord([]byte("short"))
	if err != ErrCorruptData {
		t.Errorf("expected ErrCorruptData, got %v", err)
	}
}

// TestDecodeInvocationRecordTooShort verifies error on short data.
func TestDecodeInvocationRecordTooShort(t *testing.T) {
	_, _, err := decodeInvocationRecord([]byte("short"))
	if err != ErrCorruptData {
		t.Errorf("expected ErrCorruptData, got %v", err)
	}
}

// TestCopyBytesNil verifies copyBytes with nil input.
func TestCopyBytesNil(t *testing.T) {
	if copyBytes(nil) != nil {
		t.Error("expected nil for nil input")
	}
}

// TestCopyBytesIsolation verifies copyBytes creates an independent copy.
func TestCopyBytesIsolation(t *testing.T) {
	original := []byte{1, 2, 3}
	cp := copyBytes(original)
	cp[0] = 99
	if original[0] == 99 {
		t.Error("copy should not affect original")
	}
}
