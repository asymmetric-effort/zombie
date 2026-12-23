package merkle

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestEmptyTree verifies that a new tree has an empty root hash.
func TestEmptyTree(t *testing.T) {
	tree := NewTree()
	if tree.RootHash() != EmptyHash {
		t.Error("empty tree should have EmptyHash")
	}
	if tree.Len() != 0 {
		t.Errorf("Len = %d, want 0", tree.Len())
	}
}

// TestSetAndGet verifies basic insert and retrieval.
func TestSetAndGet(t *testing.T) {
	tree := NewTree()
	tree.Set([]byte("key1"), []byte("val1"))

	v, ok := tree.Get([]byte("key1"))
	if !ok {
		t.Fatal("key1 not found")
	}
	if !bytes.Equal(v, []byte("val1")) {
		t.Errorf("value = %q, want %q", v, "val1")
	}
}

// TestGetMissing verifies Get returns false for nonexistent keys.
func TestGetMissing(t *testing.T) {
	tree := NewTree()
	_, ok := tree.Get([]byte("missing"))
	if ok {
		t.Error("expected ok=false for missing key")
	}
}

// TestRootHashChanges verifies that the root hash changes when data changes.
func TestRootHashChanges(t *testing.T) {
	tree := NewTree()
	tree.Set([]byte("a"), []byte("1"))
	h1 := tree.RootHash()

	tree.Set([]byte("b"), []byte("2"))
	h2 := tree.RootHash()

	if h1 == h2 {
		t.Error("root hash should change after adding a key")
	}

	tree.Set([]byte("a"), []byte("updated"))
	h3 := tree.RootHash()

	if h2 == h3 {
		t.Error("root hash should change after updating a value")
	}
}

// TestDelete verifies key deletion.
func TestDelete(t *testing.T) {
	tree := NewTree()
	tree.Set([]byte("a"), []byte("1"))
	tree.Set([]byte("b"), []byte("2"))

	if !tree.Delete([]byte("a")) {
		t.Error("Delete returned false for existing key")
	}
	if tree.Delete([]byte("a")) {
		t.Error("Delete returned true for already-deleted key")
	}

	_, ok := tree.Get([]byte("a"))
	if ok {
		t.Error("key still found after delete")
	}
	if tree.Len() != 1 {
		t.Errorf("Len = %d, want 1", tree.Len())
	}
}

// TestKeys verifies sorted key listing.
func TestKeys(t *testing.T) {
	tree := NewTree()
	tree.Set([]byte("c"), []byte("3"))
	tree.Set([]byte("a"), []byte("1"))
	tree.Set([]byte("b"), []byte("2"))

	keys := tree.Keys()
	if len(keys) != 3 {
		t.Fatalf("len(keys) = %d, want 3", len(keys))
	}
	expected := []string{"a", "b", "c"}
	for i, k := range keys {
		if string(k) != expected[i] {
			t.Errorf("keys[%d] = %q, want %q", i, k, expected[i])
		}
	}
}

// TestDiff verifies diffing two trees.
func TestDiff(t *testing.T) {
	t1 := NewTree()
	t1.Set([]byte("a"), []byte("1"))
	t1.Set([]byte("b"), []byte("2"))
	t1.Set([]byte("c"), []byte("3"))

	t2 := NewTree()
	t2.Set([]byte("a"), []byte("1"))
	t2.Set([]byte("b"), []byte("modified"))
	t2.Set([]byte("d"), []byte("4"))

	diff := t1.Diff(t2)
	// Expected diffs: b (different value), c (only in t1), d (only in t2).
	if len(diff) != 3 {
		t.Fatalf("diff length = %d, want 3; diff = %v", len(diff), diffStrings(diff))
	}

	expected := []string{"b", "c", "d"}
	for i, d := range diff {
		if string(d) != expected[i] {
			t.Errorf("diff[%d] = %q, want %q", i, d, expected[i])
		}
	}
}

// TestDiffIdentical verifies that identical trees have no diff.
func TestDiffIdentical(t *testing.T) {
	t1 := NewTree()
	t1.Set([]byte("a"), []byte("1"))

	t2 := NewTree()
	t2.Set([]byte("a"), []byte("1"))

	if t1.RootHash() != t2.RootHash() {
		t.Error("identical trees should have same root hash")
	}

	diff := t1.Diff(t2)
	if len(diff) != 0 {
		t.Errorf("expected no diff, got %v", diffStrings(diff))
	}
}

// TestSnapshot verifies snapshot returns a copy of all data.
func TestSnapshot(t *testing.T) {
	tree := NewTree()
	tree.Set([]byte("x"), []byte("y"))

	snap := tree.Snapshot()
	if len(snap) != 1 {
		t.Fatalf("snapshot size = %d, want 1", len(snap))
	}
	if !bytes.Equal(snap["x"], []byte("y")) {
		t.Errorf("snapshot[x] = %q, want %q", snap["x"], "y")
	}
}

// TestStoreRoundTrip verifies store persistence and reload.
func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "store.dat")

	s, err := NewStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Set([]byte("key1"), []byte("val1")); err != nil {
		t.Fatal(err)
	}
	if err := s.Set([]byte("key2"), []byte("val2")); err != nil {
		t.Fatal(err)
	}

	h1 := s.RootHash()

	// Reload from disk.
	s2, err := NewStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}

	v, err := s2.Get([]byte("key1"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(v, []byte("val1")) {
		t.Errorf("value = %q, want %q", v, "val1")
	}

	h2 := s2.RootHash()
	if h1 != h2 {
		t.Error("root hash mismatch after reload")
	}
}

// TestStoreDelete verifies store deletion and persistence.
func TestStoreDelete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "store.dat")

	s, err := NewStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}

	_ = s.Set([]byte("a"), []byte("1"))
	_ = s.Set([]byte("b"), []byte("2"))

	if err := s.Delete([]byte("a")); err != nil {
		t.Fatal(err)
	}

	keys := s.Keys()
	if len(keys) != 1 {
		t.Fatalf("keys = %d, want 1", len(keys))
	}
	if string(keys[0]) != "b" {
		t.Errorf("key = %q, want %q", keys[0], "b")
	}

	// Delete missing key.
	if err := s.Delete([]byte("missing")); err != ErrKeyNotFound {
		t.Errorf("err = %v, want ErrKeyNotFound", err)
	}
}

// TestStoreNewFromMissingFile verifies that a new store with no file works.
func TestStoreNewFromMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nonexistent.dat")

	s, err := NewStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}
	if s.Tree().Len() != 0 {
		t.Error("new store should be empty")
	}
}

// TestStoreCorruptFile verifies that a corrupt file returns an error.
func TestStoreCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "corrupt.dat")

	if err := os.WriteFile(path, []byte{0xFF, 0xFF}, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := NewStore([]byte(path))
	if err == nil {
		t.Error("expected error for corrupt file")
	}
}

func diffStrings(d [][]byte) []string {
	out := make([]string, len(d))
	for i, b := range d {
		out[i] = string(b)
	}
	return out
}
