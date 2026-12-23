package stats

import (
	"sync"
)

// Numeric is the constraint for types supported by stats keys.
type Numeric interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64
}

// Emittable is the constraint for types supported by stats keys and counters.
type Emittable interface {
	Numeric | ~bool
}

// entry is one stats key/value pair stored for flushing.
type entry struct {
	name  []byte
	value any
}

var (
	mu      sync.Mutex
	entries []entry
)

// Key is a typed stats key that emits values of type T.
type Key[T Emittable] struct {
	name []byte
}

// CreateKey creates a new typed stats key with the given name.
// The name is converted to a byte slice once and reused.
func CreateKey[T Emittable](name []byte) *Key[T] {
	nameCopy := make([]byte, len(name))
	copy(nameCopy, name)
	return &Key[T]{name: nameCopy}
}

// Emit records a value for this key.
func (k *Key[T]) Emit(value T) {
	mu.Lock()
	entries = append(entries, entry{name: k.name, value: value})
	mu.Unlock()
}

// Name returns the name of the key. Used for testing.
func (k *Key[T]) Name() []byte {
	return k.name
}
