package secret

import (
	"bytes"
	"testing"
)

func TestEncryptNilPlaintext2(t *testing.T) {
	key, _ := GenerateKey()
	ct, err := Encrypt(key, nil)
	if err != nil {
		t.Fatal(err)
	}
	pt, err := Decrypt(key, ct)
	if err != nil {
		t.Fatal(err)
	}
	if len(pt) != 0 {
		t.Errorf("expected empty, got %q", pt)
	}
}

func TestKeyManagerClusterKeyCopied2(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	clusterKey[0] ^= 0xFF
	fnID := [16]byte{1}
	nsKey, err := km.GetNamespaceKey(fnID)
	if err != nil {
		t.Fatal(err)
	}
	if len(nsKey) != KeySize {
		t.Errorf("size = %d, want %d", len(nsKey), KeySize)
	}
}

func TestGetNamespaceKeyDifferentFunctions2(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	keys := make([][]byte, 5)
	for i := 0; i < 5; i++ {
		fnID := [16]byte{byte(i)}
		keys[i], _ = km.GetNamespaceKey(fnID)
	}
	for i := 0; i < 5; i++ {
		for j := i + 1; j < 5; j++ {
			if bytes.Equal(keys[i], keys[j]) {
				t.Errorf("keys[%d] == keys[%d]", i, j)
			}
		}
	}
}

func TestStorageDeleteAll2(t *testing.T) {
	clusterKey, _ := GenerateKey()
	km, _ := NewKeyManager(clusterKey)
	store := NewStorage(km)
	fnID := [16]byte{1}
	for i := 0; i < 5; i++ {
		_ = store.Set(fnID, []byte{byte(i)}, []byte{byte(i), byte(i)})
	}
	names := store.List(fnID)
	for _, n := range names {
		_ = store.Delete(fnID, n)
	}
	if names = store.List(fnID); len(names) != 0 {
		t.Errorf("expected 0, got %d", len(names))
	}
}

func TestClearBytesNil2(t *testing.T) {
	clearBytes(nil)
}

func TestEncryptDecryptBinaryData2(t *testing.T) {
	key, _ := GenerateKey()
	data := make([]byte, 256)
	for i := range data {
		data[i] = byte(i)
	}
	ct, _ := Encrypt(key, data)
	pt, _ := Decrypt(key, ct)
	if !bytes.Equal(pt, data) {
		t.Error("mismatch")
	}
}
