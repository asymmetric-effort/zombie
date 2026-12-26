package secrets

import (
	"errors"
	"sync"

	"github.com/asymmetric-effort/zombie/sdk/internal"
)

var (
	// ErrNotFound is returned when a secret does not exist.
	ErrNotFound = errors.New("secret not found")

	secretsMu sync.Mutex

	// secretStore is a fallback in-memory store for secrets when sockets
	// are unavailable. When a cfg socket is available, all calls go through
	// it to zombied.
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

// hasCfgSocket returns true if the cfg socket is available.
func hasCfgSocket() bool {
	conn := internal.ActiveConn
	return conn != nil && conn.CfgConn != nil
}

// Get retrieves a secret by name and returns its plain text as a Value.
// Returns an error if the secret does not exist.
// When a cfg socket is available, the request goes through it to zombied.
// Otherwise falls back to an in-memory store for testing.
func Get(name []byte) (*Value, error) {
	if hasCfgSocket() {
		req := &internal.CfgWireRequest{
			Op:  int32(internal.CfgOpSecretGet),
			Key: name,
		}
		resp, err := internal.CfgRoundTrip(req)
		if err != nil {
			return nil, err
		}
		if !resp.Ok {
			return nil, ErrNotFound
		}
		return NewValue(resp.Value), nil
	}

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
// When a cfg socket is available, the request goes through it to zombied.
// Otherwise falls back to an in-memory store for testing.
func Set(name []byte, value *Value, encrypt bool) error {
	if value.IsDestroyed() {
		return ErrDestroyed
	}

	if hasCfgSocket() {
		data, err := value.Bytes()
		if err != nil {
			return err
		}
		req := &internal.CfgWireRequest{
			Op:      int32(internal.CfgOpSecretSet),
			Key:     name,
			Value:   data,
			Encrypt: encrypt,
		}
		resp, rErr := internal.CfgRoundTrip(req)
		if rErr != nil {
			return rErr
		}
		if !resp.Ok {
			if len(resp.Error) > 0 {
				return errors.New(string(resp.Error))
			}
			return internal.ErrCfgSocketIO
		}
		return nil
	}

	secretsMu.Lock()
	defer secretsMu.Unlock()

	secretStore[string(name)] = value
	return nil
}

// List returns the names of all secrets, without their values.
// When a cfg socket is available, the request goes through it to zombied.
// Otherwise falls back to an in-memory store for testing.
func List() ([][]byte, error) {
	if hasCfgSocket() {
		req := &internal.CfgWireRequest{
			Op: int32(internal.CfgOpSecretList),
		}
		resp, err := internal.CfgRoundTrip(req)
		if err != nil {
			return nil, err
		}
		if !resp.Ok {
			return nil, internal.ErrCfgSocketIO
		}
		names := make([][]byte, 0, len(resp.Keys))
		for _, k := range resp.Keys {
			nameCopy := make([]byte, len(k))
			copy(nameCopy, k)
			names = append(names, nameCopy)
		}
		return names, nil
	}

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
