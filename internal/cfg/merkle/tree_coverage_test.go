package merkle

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStoreGetMissing verifies ErrKeyNotFound for missing keys.
func TestStoreGetMissing(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.Get([]byte("missing"))
	if err != ErrKeyNotFound {
		t.Errorf("err = %v, want ErrKeyNotFound", err)
	}
}

// TestStoreKeys verifies sorted keys after multiple operations.
func TestStoreKeys(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore([]byte(filepath.Join(dir, "store.dat")))
	if err != nil {
		t.Fatal(err)
	}

	_ = s.Set([]byte("c"), []byte("3"))
	_ = s.Set([]byte("a"), []byte("1"))
	_ = s.Set([]byte("b"), []byte("2"))

	keys := s.Keys()
	if len(keys) != 3 {
		t.Fatalf("expected 3 keys, got %d", len(keys))
	}
	expected := []string{"a", "b", "c"}
	for i, k := range keys {
		if string(k) != expected[i] {
			t.Errorf("keys[%d] = %q, want %q", i, k, expected[i])
		}
	}
}

// TestStorePersistReload verifies data survives reload.
func TestStorePersistReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "store.dat")

	s, err := NewStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Set([]byte("key"), []byte("value"))

	// Reload.
	s2, err := NewStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}
	v, err := s2.Get([]byte("key"))
	if err != nil {
		t.Fatal(err)
	}
	if string(v) != "value" {
		t.Errorf("value = %q, want %q", v, "value")
	}
}

// TestParseEntryTruncatedKey verifies error for truncated key.
func TestParseEntryTruncatedKey(t *testing.T) {
	// 4 bytes saying key length is 100, but no key data.
	data := []byte{0, 0, 0, 100}
	_, _, _, err := parseEntry(data)
	if err == nil {
		t.Error("expected error for truncated key")
	}
}

// TestParseEntryTruncatedValueLength verifies error for truncated value length.
func TestParseEntryTruncatedValueLength(t *testing.T) {
	// Key length 1, key byte, then no value length.
	data := []byte{0, 0, 0, 1, 'a'}
	_, _, _, err := parseEntry(data)
	if err == nil {
		t.Error("expected error for truncated value length")
	}
}

// TestParseEntryTruncatedValue verifies error for truncated value.
func TestParseEntryTruncatedValue(t *testing.T) {
	// Key length 1, key byte, value length 100, but no value.
	data := []byte{0, 0, 0, 1, 'a', 0, 0, 0, 100}
	_, _, _, err := parseEntry(data)
	if err == nil {
		t.Error("expected error for truncated value")
	}
}

// TestParseEntryTooShort verifies error for data too short for key length.
func TestParseEntryTooShort(t *testing.T) {
	_, _, _, err := parseEntry([]byte{1, 2})
	if err == nil {
		t.Error("expected error for too-short data")
	}
}

// TestCopyBytesNil verifies nil passthrough.
func TestCopyBytesNil(t *testing.T) {
	if copyBytes(nil) != nil {
		t.Error("expected nil")
	}
}

// TestCopyBytesIsolation verifies copy independence.
func TestCopyBytesIsolation(t *testing.T) {
	orig := []byte("hello")
	cp := copyBytes(orig)
	cp[0] = 'X'
	if orig[0] == 'X' {
		t.Error("copy affected original")
	}
}

// TestTreeOddNumberOfLeaves verifies tree build with odd number of leaves.
func TestTreeOddNumberOfLeaves(t *testing.T) {
	tree := NewTree()
	tree.Set([]byte("a"), []byte("1"))
	tree.Set([]byte("b"), []byte("2"))
	tree.Set([]byte("c"), []byte("3"))

	h := tree.RootHash()
	if h == EmptyHash {
		t.Error("non-empty tree should not have EmptyHash")
	}
}

// TestTreeDeleteToEmpty verifies tree returns to empty state.
func TestTreeDeleteToEmpty(t *testing.T) {
	tree := NewTree()
	tree.Set([]byte("a"), []byte("1"))
	tree.Delete([]byte("a"))

	if tree.RootHash() != EmptyHash {
		t.Error("empty tree after delete should have EmptyHash")
	}
	if tree.Len() != 0 {
		t.Error("Len should be 0 after deleting all keys")
	}
}

// TestStoreCorruptTruncatedValue verifies error for file with truncated value.
func TestStoreCorruptTruncatedValue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "corrupt.dat")

	// Key length 1, key 'a', value length 100 (but no value data).
	data := []byte{0, 0, 0, 1, 'a', 0, 0, 0, 100}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := NewStore([]byte(path))
	if err == nil {
		t.Error("expected error for corrupt file")
	}
}

// TestStorePersistCreatesDir verifies that persist creates parent directories.
func TestStorePersistCreatesDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deep", "nested", "store.dat")

	s, err := NewStore([]byte(path))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Set([]byte("key"), []byte("val")); err != nil {
		t.Fatal(err)
	}

	// Verify file was created.
	if _, err := os.Stat(path); err != nil {
		t.Errorf("store file not created: %v", err)
	}
}
