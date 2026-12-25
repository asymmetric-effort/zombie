package namespace

import (
	"bytes"
	"errors"
	"testing"

	"github.com/asymmetric-effort/zombie/internal/cfg/merkle"
)

func fnID(b byte) [16]byte {
	return [16]byte{b}
}

// TestSetAndGet verifies namespace set and get.
func TestSetAndGet(t *testing.T) {
	m := NewManager()

	m.Set(fnID(1), []byte("key"), []byte("val"))

	v, err := m.Get(fnID(1), []byte("key"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(v, []byte("val")) {
		t.Errorf("value = %q, want %q", v, "val")
	}
}

// TestGetMissingNamespace verifies error for nonexistent namespace.
func TestGetMissingNamespace(t *testing.T) {
	m := NewManager()
	_, err := m.Get(fnID(99), []byte("key"))
	if err != ErrKeyNotFound {
		t.Errorf("err = %v, want ErrKeyNotFound", err)
	}
}

// TestGetMissingKey verifies error for missing key in existing namespace.
func TestGetMissingKey(t *testing.T) {
	m := NewManager()
	m.Set(fnID(1), []byte("a"), []byte("1"))

	_, err := m.Get(fnID(1), []byte("missing"))
	if err != ErrKeyNotFound {
		t.Errorf("err = %v, want ErrKeyNotFound", err)
	}
}

// TestNamespaceIsolation verifies that namespaces are isolated.
func TestNamespaceIsolation(t *testing.T) {
	m := NewManager()

	m.Set(fnID(1), []byte("key"), []byte("from-fn1"))
	m.Set(fnID(2), []byte("key"), []byte("from-fn2"))

	v1, _ := m.Get(fnID(1), []byte("key"))
	v2, _ := m.Get(fnID(2), []byte("key"))

	if bytes.Equal(v1, v2) {
		t.Error("namespaces should be isolated")
	}
	if string(v1) != "from-fn1" {
		t.Errorf("fn1 value = %q", v1)
	}
	if string(v2) != "from-fn2" {
		t.Errorf("fn2 value = %q", v2)
	}
}

// TestDelete verifies key deletion within a namespace.
func TestDelete(t *testing.T) {
	m := NewManager()
	m.Set(fnID(1), []byte("key"), []byte("val"))

	if err := m.Delete(fnID(1), []byte("key")); err != nil {
		t.Fatal(err)
	}

	_, err := m.Get(fnID(1), []byte("key"))
	if err != ErrKeyNotFound {
		t.Error("key should be deleted")
	}
}

// TestDeleteMissing verifies error for deleting nonexistent key.
func TestDeleteMissing(t *testing.T) {
	m := NewManager()

	if err := m.Delete(fnID(99), []byte("key")); err != ErrKeyNotFound {
		t.Errorf("err = %v, want ErrKeyNotFound", err)
	}

	m.Set(fnID(1), []byte("a"), []byte("1"))
	if err := m.Delete(fnID(1), []byte("missing")); err != ErrKeyNotFound {
		t.Errorf("err = %v, want ErrKeyNotFound", err)
	}
}

// TestList verifies key listing.
func TestList(t *testing.T) {
	m := NewManager()
	m.Set(fnID(1), []byte("b"), []byte("2"))
	m.Set(fnID(1), []byte("a"), []byte("1"))

	keys := m.List(fnID(1))
	if len(keys) != 2 {
		t.Fatalf("keys = %d, want 2", len(keys))
	}
	if string(keys[0]) != "a" || string(keys[1]) != "b" {
		t.Errorf("keys = %v, want [a, b]", keys)
	}
}

// TestListEmpty verifies List returns nil for nonexistent namespace.
func TestListEmpty(t *testing.T) {
	m := NewManager()
	if keys := m.List(fnID(99)); keys != nil {
		t.Errorf("expected nil, got %v", keys)
	}
}

// TestRootHash verifies root hash changes and isolation.
func TestRootHash(t *testing.T) {
	m := NewManager()

	if m.RootHash(fnID(1)) != merkle.EmptyHash {
		t.Error("empty namespace should have EmptyHash")
	}

	m.Set(fnID(1), []byte("key"), []byte("val"))
	h1 := m.RootHash(fnID(1))
	if h1 == merkle.EmptyHash {
		t.Error("non-empty namespace should not have EmptyHash")
	}

	m.Set(fnID(2), []byte("key"), []byte("val"))
	h2 := m.RootHash(fnID(2))

	if h1 != h2 {
		t.Error("same data should produce same hash")
	}
}

// TestExists verifies namespace existence check.
func TestExists(t *testing.T) {
	m := NewManager()

	if m.Exists(fnID(1)) {
		t.Error("namespace should not exist yet")
	}

	m.Set(fnID(1), []byte("key"), []byte("val"))
	if !m.Exists(fnID(1)) {
		t.Error("namespace should exist after Set")
	}
}

// TestCount verifies namespace count.
func TestCount(t *testing.T) {
	m := NewManager()
	if m.Count() != 0 {
		t.Errorf("Count = %d, want 0", m.Count())
	}

	m.Set(fnID(1), []byte("a"), []byte("1"))
	m.Set(fnID(2), []byte("b"), []byte("2"))

	if m.Count() != 2 {
		t.Errorf("Count = %d, want 2", m.Count())
	}
}

// TestFunctionIDs verifies listing function IDs.
func TestFunctionIDs(t *testing.T) {
	m := NewManager()
	m.Set(fnID(1), []byte("a"), []byte("1"))
	m.Set(fnID(2), []byte("b"), []byte("2"))

	ids := m.FunctionIDs()
	if len(ids) != 2 {
		t.Errorf("FunctionIDs = %d, want 2", len(ids))
	}
}

// TestListExcludesSecrets verifies that List excludes keys set via SetSecret.
func TestListExcludesSecrets(t *testing.T) {
	m := NewManager()
	_ = m.Set(fnID(1), []byte("regular"), []byte("val1"))
	_ = m.SetSecret(fnID(1), []byte("secret"), []byte("val2"))
	_ = m.Set(fnID(1), []byte("another"), []byte("val3"))

	keys := m.List(fnID(1))
	found := make(map[string]bool)
	for _, k := range keys {
		found[string(k)] = true
	}

	if found["secret"] {
		t.Error("List should not include secret key")
	}
	if !found["regular"] {
		t.Error("List should include regular key 'regular'")
	}
	if !found["another"] {
		t.Error("List should include regular key 'another'")
	}
	if len(keys) != 2 {
		t.Errorf("expected 2 keys, got %d", len(keys))
	}

	// Verify secret is still accessible via Get.
	v, err := m.Get(fnID(1), []byte("secret"))
	if err != nil {
		t.Fatalf("secret should be accessible via Get: %v", err)
	}
	if !bytes.Equal(v, []byte("val2")) {
		t.Errorf("secret value = %q, want %q", v, "val2")
	}
}

// TestSetSecretReturnsError verifies SetSecret returns an error when locked.
func TestSetSecretReturnsError(t *testing.T) {
	m := NewManager()
	m.SetLockChecker(&mockLocker{err: ErrKeyNotFound})
	err := m.SetSecret(fnID(1), []byte("k"), []byte("v"))
	if err != ErrKeyNotFound {
		t.Errorf("expected ErrKeyNotFound, got %v", err)
	}
}

// mockLocker is a LockChecker for testing.
type mockLocker struct {
	err error
}

func (l *mockLocker) IsLocked() error {
	return l.err
}

// TestSetReturnsLockError verifies Set returns an error when the namespace is locked.
func TestSetReturnsLockError(t *testing.T) {
	m := NewManager()
	lockErr := errors.New("quorum lock: insufficient hosts online")
	m.SetLockChecker(&mockLocker{err: lockErr})

	err := m.Set(fnID(1), []byte("key"), []byte("val"))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != lockErr.Error() {
		t.Errorf("expected %v, got %v", lockErr, err)
	}
}

// TestDeleteReturnsLockError verifies Delete returns an error when locked.
func TestDeleteReturnsLockError(t *testing.T) {
	m := NewManager()
	// First set a key without a lock.
	_ = m.Set(fnID(1), []byte("key"), []byte("val"))

	lockErr := errors.New("host lock: host not online long enough")
	m.SetLockChecker(&mockLocker{err: lockErr})

	err := m.Delete(fnID(1), []byte("key"))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != lockErr.Error() {
		t.Errorf("expected %v, got %v", lockErr, err)
	}
}

// TestSetSucceedsWhenUnlocked verifies Set works when LockChecker returns nil.
func TestSetSucceedsWhenUnlocked(t *testing.T) {
	m := NewManager()
	m.SetLockChecker(&mockLocker{err: nil})

	err := m.Set(fnID(1), []byte("key"), []byte("val"))
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	v, getErr := m.Get(fnID(1), []byte("key"))
	if getErr != nil {
		t.Fatal(getErr)
	}
	if !bytes.Equal(v, []byte("val")) {
		t.Errorf("value = %q, want %q", v, "val")
	}
}

// TestCreatedOnFirstUse verifies lazy creation.
func TestCreatedOnFirstUse(t *testing.T) {
	m := NewManager()

	// Setting a key creates the namespace.
	m.Set(fnID(1), []byte("key"), []byte("val"))
	if !m.Exists(fnID(1)) {
		t.Error("namespace should be created on first Set")
	}

	tree := m.Tree(fnID(1))
	if tree == nil {
		t.Error("Tree should not be nil")
	}
}
