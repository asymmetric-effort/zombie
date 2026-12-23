package secret

import (
	"bytes"
	"testing"
)

// TestSetEncryptedNamespaceKey verifies storing pre-encrypted namespace keys.
func TestSetEncryptedNamespaceKey(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, err := NewKeyManager(clusterKey)
	if err != nil {
		t.Fatal(err)
	}

	fnID := [16]byte{1}

	// Generate a namespace key and encrypt it.
	nsKey, _ := GenerateKey()
	encrypted, err := Encrypt(clusterKey, nsKey)
	if err != nil {
		t.Fatal(err)
	}

	// Set the encrypted key.
	km.SetEncryptedNamespaceKey(fnID, encrypted)

	if !km.HasNamespaceKey(fnID) {
		t.Error("should have namespace key after SetEncryptedNamespaceKey")
	}

	// Get should decrypt it.
	got, err := km.GetNamespaceKey(fnID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, nsKey) {
		t.Error("decrypted key does not match original")
	}
}

// TestSetEncryptedNamespaceKeyCopiesData verifies data is copied.
func TestSetEncryptedNamespaceKeyCopiesData(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)

	fnID := [16]byte{1}
	encrypted := []byte("encrypted-data-placeholder")
	km.SetEncryptedNamespaceKey(fnID, encrypted)

	// Modify the original.
	encrypted[0] = 'X'

	// The stored copy should not be affected.
	if km.HasNamespaceKey(fnID) {
		// Verify stored data was not modified.
		km.mu.Lock()
		stored := km.namespaceKeys[fnID]
		km.mu.Unlock()
		if stored[0] == 'X' {
			t.Error("modification of original affected stored key")
		}
	}
}

// TestEncryptEmptyPlaintext verifies encrypting empty data.
func TestEncryptEmptyPlaintext(t *testing.T) {
	key, _ := GenerateKey()
	ct, err := Encrypt(key, []byte{})
	if err != nil {
		t.Fatal(err)
	}

	pt, err := Decrypt(key, ct)
	if err != nil {
		t.Fatal(err)
	}
	if len(pt) != 0 {
		t.Errorf("expected empty plaintext, got %q", pt)
	}
}

// TestStorageDeleteMissingNamespace verifies error when namespace doesn't exist.
func TestStorageDeleteMissingNamespace(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	fnID := [16]byte{99}
	err := store.Delete(fnID, []byte("key"))
	if err != ErrSecretNotFound {
		t.Errorf("err = %v, want ErrSecretNotFound", err)
	}
}

// TestStorageDeleteMissingKey verifies error when key doesn't exist in namespace.
func TestStorageDeleteMissingKey(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	fnID := [16]byte{1}
	// Set a key to create the namespace.
	_ = store.Set(fnID, []byte("exists"), []byte("val"))

	// Delete a different key.
	err := store.Delete(fnID, []byte("missing"))
	if err != ErrSecretNotFound {
		t.Errorf("err = %v, want ErrSecretNotFound", err)
	}
}

// TestStorageGetMissingKey verifies error for missing key in existing namespace.
func TestStorageGetMissingKey(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	fnID := [16]byte{1}
	_ = store.Set(fnID, []byte("exists"), []byte("val"))

	_, err := store.Get(fnID, []byte("missing"))
	if err != ErrSecretNotFound {
		t.Errorf("err = %v, want ErrSecretNotFound", err)
	}
}

// TestClearBytes verifies byte clearing.
func TestClearBytes(t *testing.T) {
	b := []byte{1, 2, 3, 4, 5}
	clearBytes(b)
	for i, v := range b {
		if v != 0 {
			t.Errorf("b[%d] = %d, want 0", i, v)
		}
	}
}

// TestClearBytesEmpty verifies clearing empty slice.
func TestClearBytesEmpty(t *testing.T) {
	clearBytes([]byte{}) // Should not panic.
}

// TestEncryptLargeData verifies encrypting larger data.
func TestEncryptLargeData(t *testing.T) {
	key, _ := GenerateKey()
	data := make([]byte, 10000)
	for i := range data {
		data[i] = byte(i % 256)
	}

	ct, err := Encrypt(key, data)
	if err != nil {
		t.Fatal(err)
	}

	pt, err := Decrypt(key, ct)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pt, data) {
		t.Error("decrypted data does not match original")
	}
}

// TestGetNamespaceKeyIdempotent verifies same key returned on repeated calls.
func TestGetNamespaceKeyIdempotent(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)

	fnID := [16]byte{1}
	k1, _ := km.GetNamespaceKey(fnID)
	k2, _ := km.GetNamespaceKey(fnID)
	k3, _ := km.GetNamespaceKey(fnID)

	if !bytes.Equal(k1, k2) || !bytes.Equal(k2, k3) {
		t.Error("namespace key should be the same across calls")
	}
}

// TestStorageSetGetMultiple verifies multiple secrets in same namespace.
func TestStorageSetGetMultiple(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	fnID := [16]byte{1}
	for i := 0; i < 10; i++ {
		name := []byte("secret-" + string(rune('a'+i)))
		value := []byte("value-" + string(rune('0'+i)))
		if err := store.Set(fnID, name, value); err != nil {
			t.Fatalf("Set %d: %v", i, err)
		}
	}

	names := store.List(fnID)
	if len(names) != 10 {
		t.Errorf("expected 10 secrets, got %d", len(names))
	}

	// Verify each can be retrieved.
	for i := 0; i < 10; i++ {
		name := []byte("secret-" + string(rune('a'+i)))
		expected := []byte("value-" + string(rune('0'+i)))
		got, err := store.Get(fnID, name)
		if err != nil {
			t.Fatalf("Get %d: %v", i, err)
		}
		if !bytes.Equal(got, expected) {
			t.Errorf("secret %d: got %q, want %q", i, got, expected)
		}
	}
}

// TestStorageOverwrite verifies overwriting a secret.
func TestStorageOverwrite(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	fnID := [16]byte{1}
	_ = store.Set(fnID, []byte("key"), []byte("original"))
	_ = store.Set(fnID, []byte("key"), []byte("updated"))

	got, _ := store.Get(fnID, []byte("key"))
	if string(got) != "updated" {
		t.Errorf("got %q, want %q", got, "updated")
	}
}

// TestDecryptCorruptCiphertext verifies decryption fails for corrupt data.
func TestDecryptCorruptCiphertext(t *testing.T) {
	key, _ := GenerateKey()
	ct, _ := Encrypt(key, []byte("test"))

	// Corrupt the ciphertext.
	ct[len(ct)-1] ^= 0xFF

	_, err := Decrypt(key, ct)
	if err != ErrDecryptionFailed {
		t.Errorf("err = %v, want ErrDecryptionFailed", err)
	}
}

// TestDecryptEmptyCiphertext verifies decryption fails for ciphertext
// that is too short to contain a nonce.
func TestDecryptEmptyCiphertext(t *testing.T) {
	key, _ := GenerateKey()
	_, err := Decrypt(key, nil)
	if err != ErrDecryptionFailed {
		t.Errorf("err = %v, want ErrDecryptionFailed", err)
	}
}

// TestDecryptNonceOnlyCiphertext verifies that ciphertext containing only
// a nonce (no actual encrypted data) fails.
func TestDecryptNonceOnlyCiphertext(t *testing.T) {
	key, _ := GenerateKey()
	// AES-256-GCM nonce is 12 bytes; send exactly 12 bytes.
	_, err := Decrypt(key, make([]byte, 12))
	if err != ErrDecryptionFailed {
		t.Errorf("err = %v, want ErrDecryptionFailed", err)
	}
}

// TestMultipleFunctionsMultipleSecrets verifies concurrent namespace isolation.
func TestMultipleFunctionsMultipleSecrets(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)

	for fn := byte(0); fn < 5; fn++ {
		fnID := [16]byte{fn}
		for i := 0; i < 3; i++ {
			name := []byte{fn, byte(i)}
			value := []byte{fn, byte(i), 0xFF}
			if err := store.Set(fnID, name, value); err != nil {
				t.Fatalf("Set fn=%d, i=%d: %v", fn, i, err)
			}
		}
	}

	// Verify isolation.
	for fn := byte(0); fn < 5; fn++ {
		fnID := [16]byte{fn}
		names := store.List(fnID)
		if len(names) != 3 {
			t.Errorf("fn %d: expected 3 secrets, got %d", fn, len(names))
		}
	}
}
