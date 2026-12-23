package hub

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

// TestStorageStoreAndLoad verifies round-trip store and load.
func TestStorageStoreAndLoad(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	content := []byte("hello binary")
	hash := sha256.Sum256(content)
	name := []byte("myFunc")
	fileName := []byte("myFunc.bin")

	if err := s.Store(fileName, name, content, hash); err != nil {
		t.Fatal(err)
	}

	loaded, err := s.Load(name, hash)
	if err != nil {
		t.Fatal(err)
	}
	if string(loaded) != string(content) {
		t.Errorf("loaded = %q, want %q", loaded, content)
	}
}

// TestStorageHashMismatch verifies that Store rejects mismatched hashes.
func TestStorageHashMismatch(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	content := []byte("hello binary")
	wrongHash := sha256.Sum256([]byte("wrong"))

	err = s.Store([]byte("f.bin"), []byte("myFunc"), content, wrongHash)
	if err != ErrHashMismatch {
		t.Errorf("err = %v, want ErrHashMismatch", err)
	}
}

// TestStorageHas verifies presence check.
func TestStorageHas(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	content := []byte("binary data")
	hash := sha256.Sum256(content)
	name := []byte("fn")

	if s.Has(name, hash) {
		t.Error("expected Has=false before store")
	}

	if err := s.Store([]byte("fn.bin"), name, content, hash); err != nil {
		t.Fatal(err)
	}

	if !s.Has(name, hash) {
		t.Error("expected Has=true after store")
	}
}

// TestStorageRemove verifies deletion.
func TestStorageRemove(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	content := []byte("data")
	hash := sha256.Sum256(content)
	name := []byte("fn")

	_ = s.Store([]byte("fn.bin"), name, content, hash)

	if err := s.Remove(name, hash); err != nil {
		t.Fatal(err)
	}
	if s.Has(name, hash) {
		t.Error("expected Has=false after remove")
	}
}

// TestStorageVersions verifies listing versions.
func TestStorageVersions(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	name := []byte("fn")
	c1 := []byte("v1")
	c2 := []byte("v2")
	h1 := sha256.Sum256(c1)
	h2 := sha256.Sum256(c2)

	_ = s.Store([]byte("fn.bin"), name, c1, h1)
	_ = s.Store([]byte("fn.bin"), name, c2, h2)

	versions := s.Versions(name)
	if len(versions) != 2 {
		t.Fatalf("got %d versions, want 2", len(versions))
	}
}

// TestStorageSurvivesRestart verifies that data survives re-opening.
func TestStorageSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	content := []byte("persist me")
	hash := sha256.Sum256(content)
	name := []byte("fn")
	_ = s.Store([]byte("fn.bin"), name, content, hash)

	// Re-open storage from same directory.
	s2, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	if !s2.Has(name, hash) {
		t.Error("binary not found after re-open")
	}
	loaded, err := s2.Load(name, hash)
	if err != nil {
		t.Fatal(err)
	}
	if string(loaded) != string(content) {
		t.Errorf("loaded = %q, want %q", loaded, content)
	}

	// Check metadata was restored.
	versions := s2.Versions(name)
	if len(versions) != 1 {
		t.Fatalf("got %d versions, want 1", len(versions))
	}
	if string(versions[0].FileName) != "fn.bin" {
		t.Errorf("fileName = %q, want %q", versions[0].FileName, "fn.bin")
	}
}

// TestStorageLoadNotFound verifies error for missing binary.
func TestStorageLoadNotFound(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	var hash [32]byte
	_, err = s.Load([]byte("nonexistent"), hash)
	if err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

// TestStorageAllBinaries verifies listing all binaries.
func TestStorageAllBinaries(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	c1 := []byte("a")
	c2 := []byte("b")
	h1 := sha256.Sum256(c1)
	h2 := sha256.Sum256(c2)

	_ = s.Store([]byte("a.bin"), []byte("fn1"), c1, h1)
	_ = s.Store([]byte("b.bin"), []byte("fn2"), c2, h2)

	all := s.AllBinaries()
	if len(all) != 2 {
		t.Fatalf("got %d binaries, want 2", len(all))
	}
}

// TestStorageDuplicateStore verifies that storing the same binary twice
// does not create duplicate index entries.
func TestStorageDuplicateStore(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	content := []byte("dup")
	hash := sha256.Sum256(content)
	name := []byte("fn")

	_ = s.Store([]byte("fn.bin"), name, content, hash)
	_ = s.Store([]byte("fn.bin"), name, content, hash)

	versions := s.Versions(name)
	if len(versions) != 1 {
		t.Fatalf("got %d versions, want 1", len(versions))
	}
}

// TestHashHex verifies hex encoding round-trip.
func TestHashHex(t *testing.T) {
	h := sha256.Sum256([]byte("test"))
	hex := hashHex(h)
	if len(hex) != 64 {
		t.Fatalf("hex len = %d, want 64", len(hex))
	}
	parsed, ok := parseHashHex(hex)
	if !ok {
		t.Fatal("parseHashHex failed")
	}
	if parsed != h {
		t.Error("round-trip failed")
	}
}

// TestParseHashHexInvalid verifies rejection of bad hex strings.
func TestParseHashHexInvalid(t *testing.T) {
	cases := []string{
		"short",
		"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
		"",
	}
	for _, c := range cases {
		if _, ok := parseHashHex(c); ok {
			t.Errorf("parseHashHex(%q) = true, want false", c)
		}
	}
}

// TestStorageDir verifies Dir returns the configured directory.
func TestStorageDir(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	if string(s.Dir()) != dir {
		t.Errorf("Dir() = %q, want %q", s.Dir(), dir)
	}
}

// TestStorageRemoveNonexistent verifies no error when removing missing binary.
func TestStorageRemoveNonexistent(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}

	var hash [32]byte
	if err := s.Remove([]byte("nope"), hash); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestStorageCreatesDirOnNew verifies the storage directory is created.
func TestStorageCreatesDirOnNew(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub", "dir")
	_, err := NewStorage([]byte(dir))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Error("expected directory")
	}
}
