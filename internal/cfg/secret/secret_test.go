package secret

import (
	"bytes"
	"testing"
)

// TestEncryptDecryptRoundTrip verifies encrypt/decrypt round-trip.
func TestEncryptDecryptRoundTrip(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}

	plaintext := []byte("my secret value")
	ciphertext, err := Encrypt(key, plaintext)
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(ciphertext, plaintext) {
		t.Error("ciphertext should differ from plaintext")
	}

	decrypted, err := Decrypt(key, ciphertext)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(decrypted, plaintext) {
		t.Errorf("decrypted = %q, want %q", decrypted, plaintext)
	}
}

// TestEncryptInvalidKey verifies error on wrong key size.
func TestEncryptInvalidKey(t *testing.T) {
	_, err := Encrypt([]byte("short"), []byte("data"))
	if err != ErrInvalidKey {
		t.Errorf("err = %v, want ErrInvalidKey", err)
	}
}

// TestDecryptInvalidKey verifies error on wrong key size.
func TestDecryptInvalidKey(t *testing.T) {
	_, err := Decrypt([]byte("short"), []byte("data"))
	if err != ErrInvalidKey {
		t.Errorf("err = %v, want ErrInvalidKey", err)
	}
}

// TestDecryptWrongKey verifies decryption fails with wrong key.
func TestDecryptWrongKey(t *testing.T) {
	key1, _ := GenerateKey()
	key2, _ := GenerateKey()

	ciphertext, err := Encrypt(key1, []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}

	_, err = Decrypt(key2, ciphertext)
	if err != ErrDecryptionFailed {
		t.Errorf("err = %v, want ErrDecryptionFailed", err)
	}
}

// TestDecryptTruncated verifies error on truncated ciphertext.
func TestDecryptTruncated(t *testing.T) {
	key, _ := GenerateKey()
	_, err := Decrypt(key, []byte{1, 2, 3})
	if err != ErrDecryptionFailed {
		t.Errorf("err = %v, want ErrDecryptionFailed", err)
	}
}

// TestGenerateKey verifies key generation.
func TestGenerateKey(t *testing.T) {
	k1, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(k1) != KeySize {
		t.Errorf("key size = %d, want %d", len(k1), KeySize)
	}

	k2, _ := GenerateKey()
	if bytes.Equal(k1, k2) {
		t.Error("two generated keys should be different")
	}
}

// TestKeyManagerGetNamespaceKey verifies namespace key management.
func TestKeyManagerGetNamespaceKey(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, err := NewKeyManager(clusterKey)
	if err != nil {
		t.Fatal(err)
	}

	fnID := [16]byte{1}

	// First call creates the key.
	k1, err := km.GetNamespaceKey(fnID)
	if err != nil {
		t.Fatal(err)
	}
	if len(k1) != KeySize {
		t.Errorf("namespace key size = %d", len(k1))
	}

	// Second call returns the same key.
	k2, err := km.GetNamespaceKey(fnID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(k1, k2) {
		t.Error("same function should get same namespace key")
	}
}

// TestKeyManagerIsolation verifies that different functions get different keys.
func TestKeyManagerIsolation(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)

	k1, _ := km.GetNamespaceKey([16]byte{1})
	k2, _ := km.GetNamespaceKey([16]byte{2})

	if bytes.Equal(k1, k2) {
		t.Error("different functions should get different namespace keys")
	}
}

// TestKeyManagerInvalidClusterKey verifies error on invalid cluster key.
func TestKeyManagerInvalidClusterKey(t *testing.T) {
	_, err := NewKeyManager([]byte("too-short"))
	if err != ErrInvalidKey {
		t.Errorf("err = %v, want ErrInvalidKey", err)
	}
}

// TestKeyManagerHasNamespaceKey verifies key existence check.
func TestKeyManagerHasNamespaceKey(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)

	fnID := [16]byte{1}
	if km.HasNamespaceKey(fnID) {
		t.Error("should not have key yet")
	}

	_, _ = km.GetNamespaceKey(fnID)
	if !km.HasNamespaceKey(fnID) {
		t.Error("should have key after GetNamespaceKey")
	}
}

// TestStorageSetGetDelete verifies secret storage operations.
func TestStorageSetGetDelete(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	fnID := [16]byte{1}
	name := []byte("db-password")
	value := []byte("supersecret")

	if err := store.Set(fnID, name, value); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(fnID, name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, value) {
		t.Errorf("got = %q, want %q", got, value)
	}

	if err := store.Delete(fnID, name); err != nil {
		t.Fatal(err)
	}

	_, err = store.Get(fnID, name)
	if err != ErrSecretNotFound {
		t.Errorf("err = %v, want ErrSecretNotFound", err)
	}
}

// TestStorageGetMissing verifies error for missing secret.
func TestStorageGetMissing(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	_, err := store.Get([16]byte{99}, []byte("missing"))
	if err != ErrSecretNotFound {
		t.Errorf("err = %v, want ErrSecretNotFound", err)
	}
}

// TestStorageDeleteMissing verifies error for deleting missing secret.
func TestStorageDeleteMissing(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	if err := store.Delete([16]byte{99}, []byte("missing")); err != ErrSecretNotFound {
		t.Errorf("err = %v, want ErrSecretNotFound", err)
	}
}

// TestStorageList verifies listing secret names.
func TestStorageList(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	fnID := [16]byte{1}
	_ = store.Set(fnID, []byte("a"), []byte("1"))
	_ = store.Set(fnID, []byte("b"), []byte("2"))

	names := store.List(fnID)
	if len(names) != 2 {
		t.Fatalf("names = %d, want 2", len(names))
	}
}

// TestStorageListEmpty verifies empty list for nonexistent namespace.
func TestStorageListEmpty(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	if names := store.List([16]byte{99}); names != nil {
		t.Errorf("expected nil, got %v", names)
	}
}

// TestStorageIsolation verifies secrets are isolated per function.
func TestStorageIsolation(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	fn1 := [16]byte{1}
	fn2 := [16]byte{2}

	_ = store.Set(fn1, []byte("key"), []byte("from-fn1"))
	_ = store.Set(fn2, []byte("key"), []byte("from-fn2"))

	v1, _ := store.Get(fn1, []byte("key"))
	v2, _ := store.Get(fn2, []byte("key"))

	if bytes.Equal(v1, v2) {
		t.Error("secrets should be isolated per function")
	}
	if string(v1) != "from-fn1" {
		t.Errorf("fn1 = %q", v1)
	}
	if string(v2) != "from-fn2" {
		t.Errorf("fn2 = %q", v2)
	}
}
