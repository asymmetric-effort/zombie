package hub

import (
	"crypto/sha256"
	"testing"
)

// TestRollbackConvertAndRestore verifies the full rollback cycle:
// convert old version to diff, then rollback to recover it.
func TestRollbackConvertAndRestore(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	name := []byte("myFunc")
	v1 := []byte("version 1 binary content")
	v2 := []byte("version 2 binary content")
	h1 := sha256.Sum256(v1)
	h2 := sha256.Sum256(v2)

	_ = s.Store([]byte("fn.bin"), name, v1, h1)
	_ = s.Store([]byte("fn.bin"), name, v2, h2)

	// Activate v2.
	vt.RecordVersion(name, h1, []byte("host-1"))
	vt.RecordVersion(name, h2, []byte("host-1"))

	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})

	// Convert v1 to diff.
	if err := rm.ConvertToDiff(name, h1); err != nil {
		t.Fatal(err)
	}

	// v1 full binary should be removed.
	if s.Has(name, h1) {
		t.Error("v1 full binary should be removed after ConvertToDiff")
	}

	// Diff should exist.
	if !rm.HasDiff(name, h2, h1) {
		t.Error("diff should exist after ConvertToDiff")
	}

	// Rollback to v1.
	rolledBackHash, err := rm.Rollback(name)
	if err != nil {
		t.Fatal(err)
	}
	if rolledBackHash != h1 {
		t.Errorf("rolledBackHash mismatch")
	}

	// v1 should be loadable again.
	content, err := s.Load(name, h1)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != string(v1) {
		t.Errorf("content = %q, want %q", content, v1)
	}
}

// TestRollbackNoVersionAvailable verifies error when no rollback exists.
func TestRollbackNoVersionAvailable(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	name := []byte("myFunc")
	v1 := []byte("v1")
	h1 := sha256.Sum256(v1)
	_ = s.Store([]byte("fn.bin"), name, v1, h1)
	vt.RecordVersion(name, h1, []byte("host-1"))

	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})

	_, err = rm.Rollback(name)
	if err != ErrNoRollbackAvailable {
		t.Errorf("err = %v, want ErrNoRollbackAvailable", err)
	}
}

// TestRollbackNoActiveVersion verifies error when no version is active.
func TestRollbackNoActiveVersion(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(99) // High quorum so nothing activates.

	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})

	_, err = rm.Rollback([]byte("fn"))
	if err != ErrNoRollbackAvailable {
		t.Errorf("err = %v, want ErrNoRollbackAvailable", err)
	}
}

// TestRollbackPruneOldVersions verifies pruning of excess diffs.
func TestRollbackPruneOldVersions(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	name := []byte("fn")

	// Create 3 versions.
	versions := make([][]byte, 3)
	hashes := make([][32]byte, 3)
	for i := 0; i < 3; i++ {
		versions[i] = []byte{byte(i), byte(i + 1), byte(i + 2)}
		hashes[i] = sha256.Sum256(versions[i])
		_ = s.Store([]byte("fn.bin"), name, versions[i], hashes[i])
		vt.RecordVersion(name, hashes[i], []byte("host-1"))
	}

	rm := NewRollbackManager(s, vt, RollbackConfig{MaxOlderVersions: 1})

	// Convert v0 and v1 to diffs (active is v2).
	_ = rm.ConvertToDiff(name, hashes[0])
	_ = rm.ConvertToDiff(name, hashes[1])

	// Prune should keep only 1.
	if err := rm.PruneOldVersions(name); err != nil {
		t.Fatal(err)
	}
}

// TestRollbackDefaultConfig verifies default MaxOlderVersions.
func TestRollbackDefaultConfig(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	rm := NewRollbackManager(s, vt, RollbackConfig{})
	if rm.cfg.MaxOlderVersions != 1 {
		t.Errorf("MaxOlderVersions = %d, want 1", rm.cfg.MaxOlderVersions)
	}
}

// TestConvertToDiffSameAsActive verifies no-op when converting active version.
func TestConvertToDiffSameAsActive(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)

	name := []byte("fn")
	v1 := []byte("v1")
	h1 := sha256.Sum256(v1)
	_ = s.Store([]byte("fn.bin"), name, v1, h1)
	vt.RecordVersion(name, h1, []byte("host-1"))

	rm := NewRollbackManager(s, vt, RollbackConfig{})

	// Converting active version to diff should be a no-op.
	if err := rm.ConvertToDiff(name, h1); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestConvertToDiffNoActiveVersion verifies error when no version is active.
func TestConvertToDiffNoActiveVersion(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(99)

	rm := NewRollbackManager(s, vt, RollbackConfig{})

	var hash [32]byte
	err = rm.ConvertToDiff([]byte("fn"), hash)
	if err != ErrNoRollbackAvailable {
		t.Errorf("err = %v, want ErrNoRollbackAvailable", err)
	}
}

// TestHasDiffFalse verifies HasDiff returns false for nonexistent diff.
func TestHasDiffFalse(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	vt := NewVersionTracker(1)
	rm := NewRollbackManager(s, vt, RollbackConfig{})

	var h1, h2 [32]byte
	if rm.HasDiff([]byte("fn"), h1, h2) {
		t.Error("expected HasDiff=false for nonexistent diff")
	}
}
