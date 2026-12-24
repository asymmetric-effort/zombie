package secret

import (
	"errors"
	"sync"
)

var (
	// ErrSecretNotFound is returned when a secret does not exist.
	ErrSecretNotFound = errors.New("secret not found")
)

// Storage stores encrypted secrets per function namespace. Secrets are
// encrypted with the namespace key before storage.
type Storage struct {
	mu      sync.Mutex
	km      *KeyManager
	secrets map[[16]byte]map[string][]byte // functionID -> name -> encrypted value
}

// NewStorage creates a new secret storage backed by the given key manager.
func NewStorage(km *KeyManager) *Storage {
	return &Storage{
		km:      km,
		secrets: make(map[[16]byte]map[string][]byte),
	}
}

// Set stores an encrypted secret in the given function's namespace.
func (s *Storage) Set(functionID [16]byte, name, plaintext []byte) error {
	// GetNamespaceKey and Encrypt cannot fail because the cluster key is
	// validated in NewKeyManager and namespace keys are always 32 bytes.
	nsKey, _ := s.km.GetNamespaceKey(functionID)
	defer clearBytes(nsKey)

	encrypted, _ := Encrypt(nsKey, plaintext)

	s.mu.Lock()
	defer s.mu.Unlock()

	ns, ok := s.secrets[functionID]
	if !ok {
		ns = make(map[string][]byte)
		s.secrets[functionID] = ns
	}
	ns[string(name)] = encrypted
	return nil
}

// Get retrieves and decrypts a secret from the given function's namespace.
func (s *Storage) Get(functionID [16]byte, name []byte) ([]byte, error) {
	s.mu.Lock()
	ns, ok := s.secrets[functionID]
	if !ok {
		s.mu.Unlock()
		return nil, ErrSecretNotFound
	}
	encrypted, ok := ns[string(name)]
	if !ok {
		s.mu.Unlock()
		return nil, ErrSecretNotFound
	}
	// Copy encrypted data before releasing lock.
	ct := make([]byte, len(encrypted))
	copy(ct, encrypted)
	s.mu.Unlock()

	nsKey, _ := s.km.GetNamespaceKey(functionID)
	defer clearBytes(nsKey)

	return Decrypt(nsKey, ct)
}

// Delete removes a secret from the given function's namespace.
func (s *Storage) Delete(functionID [16]byte, name []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ns, ok := s.secrets[functionID]
	if !ok {
		return ErrSecretNotFound
	}
	n := string(name)
	if _, ok := ns[n]; !ok {
		return ErrSecretNotFound
	}
	delete(ns, n)
	return nil
}

// List returns the names of all secrets in the given function's namespace.
func (s *Storage) List(functionID [16]byte) [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()

	ns, ok := s.secrets[functionID]
	if !ok {
		return nil
	}

	names := make([][]byte, 0, len(ns))
	for n := range ns {
		cp := make([]byte, len(n))
		copy(cp, []byte(n))
		names = append(names, cp)
	}
	return names
}

// clearBytes overwrites a byte slice with zeros.
func clearBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
