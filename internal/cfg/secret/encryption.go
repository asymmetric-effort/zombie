// Package secret implements encrypted secret storage for zombie-cfg.
// Secrets are encrypted using AES-256-GCM. A cluster key encrypts
// per-namespace keys, and namespace keys encrypt the actual secrets.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"sync"
)

var (
	// ErrInvalidKey is returned when a key has the wrong size.
	ErrInvalidKey = errors.New("key must be 32 bytes for AES-256")

	// ErrDecryptionFailed is returned when ciphertext cannot be decrypted.
	ErrDecryptionFailed = errors.New("decryption failed")
)

// KeySize is the required key size for AES-256.
const KeySize = 32

// Encrypt encrypts plaintext using AES-256-GCM with the given 32-byte key.
// The returned ciphertext includes the nonce prepended.
func Encrypt(key, plaintext []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKey
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)
	return ciphertext, nil
}

// Decrypt decrypts ciphertext produced by Encrypt using the given 32-byte key.
func Decrypt(key, ciphertext []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, ErrInvalidKey
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, ErrDecryptionFailed
	}

	nonce, ct := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, ErrDecryptionFailed
	}
	return plaintext, nil
}

// GenerateKey generates a cryptographically random 32-byte key.
func GenerateKey() ([]byte, error) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	return key, nil
}

// KeyManager manages the cluster key and per-namespace encryption keys.
// The cluster key encrypts namespace keys; namespace keys encrypt secrets.
type KeyManager struct {
	mu            sync.Mutex
	clusterKey    []byte
	namespaceKeys map[[16]byte][]byte // functionID -> encrypted namespace key
}

// NewKeyManager creates a key manager with the given 32-byte cluster key.
func NewKeyManager(clusterKey []byte) (*KeyManager, error) {
	if len(clusterKey) != KeySize {
		return nil, ErrInvalidKey
	}
	ck := make([]byte, KeySize)
	copy(ck, clusterKey)
	return &KeyManager{
		clusterKey:    ck,
		namespaceKeys: make(map[[16]byte][]byte),
	}, nil
}

// GetNamespaceKey retrieves (or creates) the namespace key for a function.
// The namespace key is stored encrypted with the cluster key.
func (km *KeyManager) GetNamespaceKey(functionID [16]byte) ([]byte, error) {
	km.mu.Lock()
	defer km.mu.Unlock()

	if encrypted, ok := km.namespaceKeys[functionID]; ok {
		return Decrypt(km.clusterKey, encrypted)
	}

	// Generate a new namespace key.
	nsKey, err := GenerateKey()
	if err != nil {
		return nil, err
	}

	// Encrypt and store it.
	encrypted, err := Encrypt(km.clusterKey, nsKey)
	if err != nil {
		// Securely clear the key on failure.
		for i := range nsKey {
			nsKey[i] = 0
		}
		return nil, err
	}
	km.namespaceKeys[functionID] = encrypted

	return nsKey, nil
}

// SetEncryptedNamespaceKey stores a pre-encrypted namespace key (used during
// replication).
func (km *KeyManager) SetEncryptedNamespaceKey(functionID [16]byte, encrypted []byte) {
	km.mu.Lock()
	defer km.mu.Unlock()

	cp := make([]byte, len(encrypted))
	copy(cp, encrypted)
	km.namespaceKeys[functionID] = cp
}

// HasNamespaceKey reports whether a namespace key exists for the function.
func (km *KeyManager) HasNamespaceKey(functionID [16]byte) bool {
	km.mu.Lock()
	defer km.mu.Unlock()
	_, ok := km.namespaceKeys[functionID]
	return ok
}
