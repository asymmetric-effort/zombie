package merkle

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var (
	// ErrKeyNotFound is returned when a key does not exist in the store.
	ErrKeyNotFound = errors.New("key not found")
)

// Store is a key/value store backed by a Merkle tree with on-disk persistence.
// The on-disk format is a simple length-prefixed sequence of key/value pairs.
type Store struct {
	mu   sync.Mutex
	tree *Tree
	path []byte
}

// NewStore creates a new store at the given file path. If the file exists it
// is loaded; otherwise an empty store is created.
func NewStore(path []byte) (*Store, error) {
	s := &Store{
		tree: NewTree(),
		path: copyBytes(path),
	}
	if err := s.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

// Get retrieves a value by key.
func (s *Store) Get(key []byte) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v, ok := s.tree.Get(key)
	if !ok {
		return nil, ErrKeyNotFound
	}
	return v, nil
}

// Set inserts or updates a key/value pair and persists to disk.
func (s *Store) Set(key, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.tree.Set(key, value)
	return s.persist()
}

// Delete removes a key and persists to disk.
func (s *Store) Delete(key []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.tree.Delete(key) {
		return ErrKeyNotFound
	}
	return s.persist()
}

// Keys returns all keys in sorted order.
func (s *Store) Keys() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tree.Keys()
}

// RootHash returns the root hash of the underlying Merkle tree.
func (s *Store) RootHash() Hash {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tree.RootHash()
}

// Tree returns the underlying Merkle tree. The caller must not modify it
// without holding the store's lock.
func (s *Store) Tree() *Tree {
	return s.tree
}

// persist writes all key/value pairs to disk. Caller must hold s.mu.
func (s *Store) persist() error {
	dir := filepath.Dir(string(s.path))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	snap := s.tree.Snapshot()

	var buf []byte
	for k, v := range snap {
		kb := []byte(k)
		buf = appendEntry(buf, kb, v)
	}

	return os.WriteFile(string(s.path), buf, 0o600)
}

// load reads key/value pairs from disk into the tree. Caller must hold s.mu.
func (s *Store) load() error {
	data, err := os.ReadFile(string(s.path))
	if err != nil {
		return err
	}

	for len(data) > 0 {
		key, value, rest, parseErr := parseEntry(data)
		if parseErr != nil {
			return parseErr
		}
		s.tree.Set(key, value)
		data = rest
	}
	return nil
}

// appendEntry appends a length-prefixed key/value entry to buf.
// Format: [4-byte key len][key][4-byte value len][value].
func appendEntry(buf, key, value []byte) []byte {
	var kl [4]byte
	var vl [4]byte
	binary.BigEndian.PutUint32(kl[:], uint32(len(key)))
	binary.BigEndian.PutUint32(vl[:], uint32(len(value)))
	buf = append(buf, kl[:]...)
	buf = append(buf, key...)
	buf = append(buf, vl[:]...)
	buf = append(buf, value...)
	return buf
}

// parseEntry parses one length-prefixed key/value entry.
func parseEntry(data []byte) (key, value, rest []byte, err error) {
	if len(data) < 4 {
		return nil, nil, nil, errors.New("truncated key length")
	}
	kl := binary.BigEndian.Uint32(data[:4])
	data = data[4:]

	if uint32(len(data)) < kl {
		return nil, nil, nil, errors.New("truncated key")
	}
	key = data[:kl]
	data = data[kl:]

	if len(data) < 4 {
		return nil, nil, nil, errors.New("truncated value length")
	}
	vl := binary.BigEndian.Uint32(data[:4])
	data = data[4:]

	if uint32(len(data)) < vl {
		return nil, nil, nil, errors.New("truncated value")
	}
	value = data[:vl]
	rest = data[vl:]
	return key, value, rest, nil
}
