package cfg

import (
	"errors"
	"sync"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

var (
	// ErrNotFound is returned when a key does not exist.
	ErrNotFound = errors.New("key not found")

	// ErrConflict is returned when a Set conflicts with an existing value.
	ErrConflict = errors.New("key conflict")

	mu sync.Mutex

	// store is a fallback in-memory store for cfg data when sockets are unavailable.
	// When a cfg socket is available, all calls go through it to zombied.
	store map[string][]byte

	// secretKeys tracks keys that have been marked as secrets.
	// List() excludes these keys from the result.
	secretKeys map[string]bool
)

func init() {
	store = make(map[string][]byte)
	secretKeys = make(map[string]bool)
}

// hasCfgSocket returns true if the cfg socket is available via the active connection.
func hasCfgSocket() bool {
	conn := internal.ActiveConn
	return conn != nil && conn.CfgConn != nil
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
// When a cfg socket is available, the request goes through it to zombied.
// Otherwise falls back to an in-memory store for testing.
func Get(key []byte) ([]byte, error) {
	if hasCfgSocket() {
		req := &internal.CfgWireRequest{
			Op:  int32(internal.CfgOpGet),
			Key: key,
		}
		resp, err := internal.CfgRoundTrip(req)
		if err != nil {
			return nil, err
		}
		if !resp.Ok {
			if len(resp.Error) > 0 {
				return nil, errors.New(string(resp.Error))
			}
			return nil, ErrNotFound
		}
		result := make([]byte, len(resp.Value))
		copy(result, resp.Value)
		return result, nil
	}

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
// When a cfg socket is available, the request goes through it to zombied.
// Returns an error on conflict.
// Otherwise falls back to an in-memory store for testing.
func Set(key []byte, value []byte) error {
	if hasCfgSocket() {
		req := &internal.CfgWireRequest{
			Op:    int32(internal.CfgOpSet),
			Key:   key,
			Value: value,
		}
		resp, err := internal.CfgRoundTrip(req)
		if err != nil {
			return err
		}
		if !resp.Ok {
			if len(resp.Error) > 0 {
				return errors.New(string(resp.Error))
			}
			return ErrConflict
		}
		return nil
	}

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
// When a cfg socket is available, the request goes through it to zombied.
// Otherwise falls back to an in-memory store for testing.
func Delete(key []byte) error {
	if hasCfgSocket() {
		req := &internal.CfgWireRequest{
			Op:  int32(internal.CfgOpDelete),
			Key: key,
		}
		resp, err := internal.CfgRoundTrip(req)
		if err != nil {
			return err
		}
		if !resp.Ok {
			if len(resp.Error) > 0 {
				return errors.New(string(resp.Error))
			}
			return ErrNotFound
		}
		return nil
	}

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
// When a cfg socket is available, the request goes through it to zombied.
// Otherwise falls back to an in-memory store for testing.
func List() ([][]byte, error) {
	if hasCfgSocket() {
		req := &internal.CfgWireRequest{
			Op: int32(internal.CfgOpList),
		}
		resp, err := internal.CfgRoundTrip(req)
		if err != nil {
			return nil, err
		}
		if !resp.Ok {
			if len(resp.Error) > 0 {
				return nil, errors.New(string(resp.Error))
			}
			return nil, internal.ErrCfgSocketIO
		}
		// Filter out secret keys locally.
		mu.Lock()
		defer mu.Unlock()
		keys := make([][]byte, 0, len(resp.Keys))
		for _, k := range resp.Keys {
			if secretKeys[string(k)] {
				continue
			}
			keyCopy := make([]byte, len(k))
			copy(keyCopy, k)
			keys = append(keys, keyCopy)
		}
		return keys, nil
	}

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
