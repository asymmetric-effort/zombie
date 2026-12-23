package secrets

import (
	"errors"
	"sync"
)

var (
	// ErrNotFound is returned when a secret does not exist.
	ErrNotFound = errors.New("secret not found")

	secretsMu sync.Mutex

	// secretStore is a placeholder in-memory store for secrets.
	// Real implementation sends all calls through the cfg socket to zombied.
	secretStore map[string]*Value

	// trackedValues holds all Values created by NewValue, so DestroyAll
	// can destroy them all before exit.
	trackedMu     sync.Mutex
	trackedValues []*Value
)

func init() {
	secretStore = make(map[string]*Value)
}

// trackValue adds a value to the list of tracked values.
func trackValue(v *Value) {
	trackedMu.Lock()
	trackedValues = append(trackedValues, v)
	trackedMu.Unlock()
}

// Get retrieves a secret by name and returns its plain text as a Value.
// Returns an error if the secret does not exist.
// All calls go through the cfg socket to zombied.
// This is a placeholder that uses an in-memory store.
func Get(name []byte) (*Value, error) {
	secretsMu.Lock()
	defer secretsMu.Unlock()

	v, ok := secretStore[string(name)]
	if !ok {
		return nil, ErrNotFound
	}
	return v, nil
}

// Set stores a secret with the given name and value.
// The encrypt parameter controls whether the secret is stored encrypted
// (encryption/decryption occur in zombie-cfg, so keys are never exposed
// to the function). Returns an error if the value has been destroyed.
// All calls go through the cfg socket to zombied.
// This is a placeholder that uses an in-memory store.
func Set(name []byte, value *Value, encrypt bool) error {
	if value.IsDestroyed() {
		return ErrDestroyed
	}

	secretsMu.Lock()
	defer secretsMu.Unlock()

	secretStore[string(name)] = value
	return nil
}

// List returns the names of all secrets, without their values.
// All calls go through the cfg socket to zombied.
// This is a placeholder that uses an in-memory store.
func List() ([][]byte, error) {
	secretsMu.Lock()
	defer secretsMu.Unlock()

	names := make([][]byte, 0, len(secretStore))
	for k := range secretStore {
		nameCopy := make([]byte, len(k))
		copy(nameCopy, []byte(k))
		names = append(names, nameCopy)
	}
	return names, nil
}

// DestroyAll destroys every Value that still exists.
// The decorator calls this before any exit, including panics.
func DestroyAll() {
	trackedMu.Lock()
	values := trackedValues
	trackedValues = nil
	trackedMu.Unlock()

	for _, v := range values {
		v.Destroy()
	}
}

// Reset clears the secret store and tracked values. Used for testing.
func Reset() {
	secretsMu.Lock()
	secretStore = make(map[string]*Value)
	secretsMu.Unlock()

	trackedMu.Lock()
	trackedValues = nil
	trackedMu.Unlock()
}
