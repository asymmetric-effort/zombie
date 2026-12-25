package cfg

import (
	"errors"
	"sync"
)

var (
	// ErrNotFound is returned when a key does not exist.
	ErrNotFound = errors.New("key not found")

	// ErrConflict is returned when a Set conflicts with an existing value.
	ErrConflict = errors.New("key conflict")

	mu sync.Mutex

	// store is a placeholder in-memory store for cfg data.
	// Real implementation sends all calls through the cfg socket to zombied.
	store map[string][]byte

	// secretKeys tracks keys that have been marked as secrets.
	// List() excludes these keys from the result.
	secretKeys map[string]bool
)

func init() {
	store = make(map[string][]byte)
	secretKeys = make(map[string]bool)
}

// MarkSecret marks a key as a secret so that List() will exclude it.
// This is called by secrets.Set to ensure secret keys are not returned
// by cfg.List.
func MarkSecret(key []byte) {
	mu.Lock()
	defer mu.Unlock()
	secretKeys[string(key)] = true
}

// Get retrieves a configuration value by key.
// All calls go through the cfg socket to zombied.
// This is a placeholder that uses an in-memory store.
func Get(key []byte) ([]byte, error) {
	mu.Lock()
	defer mu.Unlock()

	v, ok := store[string(key)]
	if !ok {
		return nil, ErrNotFound
	}
	// Return a copy to prevent mutation.
	result := make([]byte, len(v))
	copy(result, v)
	return result, nil
}

// Set stores a configuration value.
// All calls go through the cfg socket to zombied.
// Returns an error on conflict.
// This is a placeholder that uses an in-memory store.
func Set(key []byte, value []byte) error {
	mu.Lock()
	defer mu.Unlock()

	k := string(key)
	// Store a copy to prevent mutation.
	v := make([]byte, len(value))
	copy(v, value)
	store[k] = v
	return nil
}

// Delete removes a configuration value by key.
// All calls go through the cfg socket to zombied.
// This is a placeholder that uses an in-memory store.
func Delete(key []byte) error {
	mu.Lock()
	defer mu.Unlock()

	k := string(key)
	if _, ok := store[k]; !ok {
		return ErrNotFound
	}
	delete(store, k)
	return nil
}

// List returns all configuration key names.
// Secret names are excluded from the result.
// All calls go through the cfg socket to zombied.
// This is a placeholder that uses an in-memory store.
func List() ([][]byte, error) {
	mu.Lock()
	defer mu.Unlock()

	keys := make([][]byte, 0, len(store))
	for k := range store {
		if secretKeys[k] {
			continue
		}
		keyCopy := make([]byte, len(k))
		copy(keyCopy, []byte(k))
		keys = append(keys, keyCopy)
	}
	return keys, nil
}

// Reset clears the configuration store and secret key set. Used for testing.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	store = make(map[string][]byte)
	secretKeys = make(map[string]bool)
}
