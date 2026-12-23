package version

import (
	"testing"
	"time"
)

// TestComputeHash verifies deterministic hash computation.
func TestComputeHash(t *testing.T) {
	ts := time.Unix(1000000, 0)
	h1 := ComputeHash(EmptyHash, ts, 1)
	h2 := ComputeHash(EmptyHash, ts, 1)

	if h1 != h2 {
		t.Error("same inputs should produce same hash")
	}

	h3 := ComputeHash(EmptyHash, ts, 2)
	if h1 == h3 {
		t.Error("different branch numbers should produce different hashes")
	}
}

// TestHistoryAppend verifies version history append and retrieval.
func TestHistoryAppend(t *testing.T) {
	h := NewHistory()
	if h.Len() != 0 {
		t.Errorf("Len = %d, want 0", h.Len())
	}

	v := Version{
		RootHash:   Hash{1},
		ParentHash: EmptyHash,
		Timestamp:  time.Now(),
	}
	h.Append(v)

	if h.Len() != 1 {
		t.Errorf("Len = %d, want 1", h.Len())
	}
	if h.Latest() != v.RootHash {
		t.Error("Latest does not match appended version")
	}
}

// TestHistoryAll verifies All returns copies.
func TestHistoryAll(t *testing.T) {
	h := NewHistory()
	h.Append(Version{RootHash: Hash{1}, Timestamp: time.Now()})
	h.Append(Version{RootHash: Hash{2}, Timestamp: time.Now()})

	all := h.All()
	if len(all) != 2 {
		t.Fatalf("len = %d, want 2", len(all))
	}
	if all[0].RootHash[0] != 1 || all[1].RootHash[0] != 2 {
		t.Error("unexpected version order")
	}
}

// TestBranchSetAndLock verifies branch creation, set, and lock.
func TestBranchSetAndLock(t *testing.T) {
	br := NewBranch([]byte("feature"), EmptyHash)

	if err := br.Set([]byte("key"), []byte("val")); err != nil {
		t.Fatal(err)
	}

	br.Lock()

	if !br.IsLocked() {
		t.Error("expected branch to be locked")
	}

	if err := br.Set([]byte("key2"), []byte("val2")); err != ErrBranchLocked {
		t.Errorf("err = %v, want ErrBranchLocked", err)
	}
}

// TestMergeBranchesNoConflict verifies a clean merge.
func TestMergeBranchesNoConflict(t *testing.T) {
	base := map[string][]byte{"existing": []byte("val")}

	b1 := NewBranch([]byte("b1"), EmptyHash)
	b1.Number = 10
	_ = b1.Set([]byte("a"), []byte("1"))
	b1.Lock()

	b2 := NewBranch([]byte("b2"), EmptyHash)
	b2.Number = 20
	_ = b2.Set([]byte("b"), []byte("2"))
	b2.Lock()

	result, err := MergeBranches(base, []*Branch{b2, b1})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.RolledBack) != 0 {
		t.Errorf("unexpected rollbacks: %v", result.RolledBack)
	}

	if string(result.Merged["a"]) != "1" {
		t.Errorf("a = %q, want %q", result.Merged["a"], "1")
	}
	if string(result.Merged["b"]) != "2" {
		t.Errorf("b = %q, want %q", result.Merged["b"], "2")
	}
	if string(result.Merged["existing"]) != "val" {
		t.Errorf("existing = %q, want %q", result.Merged["existing"], "val")
	}
}

// TestMergeBranchesConflict verifies that lower branch number wins conflicts.
func TestMergeBranchesConflict(t *testing.T) {
	base := map[string][]byte{}

	b1 := NewBranch([]byte("winner"), EmptyHash)
	b1.Number = 5
	_ = b1.Set([]byte("key"), []byte("from-winner"))
	b1.Lock()

	b2 := NewBranch([]byte("loser"), EmptyHash)
	b2.Number = 100
	_ = b2.Set([]byte("key"), []byte("from-loser"))
	b2.Lock()

	result, err := MergeBranches(base, []*Branch{b2, b1})
	if err != nil {
		t.Fatal(err)
	}

	if string(result.Merged["key"]) != "from-winner" {
		t.Errorf("key = %q, want %q", result.Merged["key"], "from-winner")
	}

	if len(result.RolledBack) != 1 {
		t.Fatalf("rollbacks = %d, want 1", len(result.RolledBack))
	}
	if string(result.RolledBack[0]) != "loser" {
		t.Errorf("rolled back = %q, want %q", result.RolledBack[0], "loser")
	}
}

// TestMergeBranchesUnlocked verifies error on unlocked branch.
func TestMergeBranchesUnlocked(t *testing.T) {
	b1 := NewBranch([]byte("unlocked"), EmptyHash)
	_ = b1.Set([]byte("a"), []byte("1"))
	// Not locked.

	_, err := MergeBranches(nil, []*Branch{b1})
	if err != ErrBranchLocked {
		t.Errorf("err = %v, want ErrBranchLocked", err)
	}
}

// TestBranchNumberRandomness verifies that branch numbers are unique.
func TestBranchNumberRandomness(t *testing.T) {
	b1 := NewBranch([]byte("a"), EmptyHash)
	b2 := NewBranch([]byte("b"), EmptyHash)

	if b1.Number == b2.Number {
		t.Error("branch numbers should be different (random)")
	}
}
