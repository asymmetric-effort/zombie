package stats

import (
	"errors"
	"math"
	"sync"
)

// CounterInt is the constraint for types supported by counters.
type CounterInt interface {
	~int32 | ~int64 | ~uint32 | ~uint64
}

var (
	// ErrWraparound is returned when a counter operation would cause wraparound.
	ErrWraparound = errors.New("counter wraparound")

	// ErrDivideByZero is returned when dividing a counter by zero.
	ErrDivideByZero = errors.New("divide by zero")
)

// Counter is a typed counter with arithmetic operations.
type Counter[T CounterInt] struct {
	mu    sync.Mutex
	name  []byte
	value T
}

// CreateCounter creates a new typed counter with the given name.
// The name is converted to a byte slice once and reused.
func CreateCounter[T CounterInt](name []byte) *Counter[T] {
	nameCopy := make([]byte, len(name))
	copy(nameCopy, name)
	return &Counter[T]{name: nameCopy}
}

// Increment adds 1 to the counter. Returns an error on wraparound.
func (c *Counter[T]) Increment() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.addLocked(1)
}

// Decrement subtracts 1 from the counter. Returns an error on wraparound.
func (c *Counter[T]) Decrement() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.subtractLocked(1)
}

// Add adds a value to the counter. Returns an error on wraparound.
func (c *Counter[T]) Add(v T) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.addLocked(v)
}

// Subtract subtracts a value from the counter. Returns an error on wraparound.
func (c *Counter[T]) Subtract(v T) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.subtractLocked(v)
}

// Multiply multiplies the counter by a value. Returns an error on wraparound.
func (c *Counter[T]) Multiply(v T) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := checkMultiplyOverflow(c.value, v); err != nil {
		return err
	}
	c.value *= v
	return nil
}

// Divide divides the counter by a value. Returns an error on divide by zero.
func (c *Counter[T]) Divide(v T) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if v == 0 {
		return ErrDivideByZero
	}
	c.value /= v
	return nil
}

// Peek returns the current value of the counter.
func (c *Counter[T]) Peek() T {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value
}

// Name returns the name of the counter. Used for testing.
func (c *Counter[T]) Name() []byte {
	return c.name
}

// emit records the current counter value as a stats entry.
func (c *Counter[T]) emit() {
	c.mu.Lock()
	v := c.value
	c.mu.Unlock()

	mu.Lock()
	entries = append(entries, entry{name: c.name, value: v})
	mu.Unlock()
}

func (c *Counter[T]) addLocked(v T) error {
	result := c.value + v
	if err := checkAddOverflow(c.value, v, result); err != nil {
		return err
	}
	c.value = result
	return nil
}

func (c *Counter[T]) subtractLocked(v T) error {
	result := c.value - v
	if err := checkSubOverflow(c.value, v, result); err != nil {
		return err
	}
	c.value = result
	return nil
}

// checkAddOverflow detects addition overflow for all supported counter types.
func checkAddOverflow[T CounterInt](a, b, result T) error {
	// Use any() type assertion to handle signed vs unsigned.
	switch any(a).(type) {
	case int32:
		av, bv := int64(any(a).(int32)), int64(any(b).(int32))
		sum := av + bv
		if sum > math.MaxInt32 || sum < math.MinInt32 {
			return ErrWraparound
		}
	case int64:
		av, bv := any(a).(int64), any(b).(int64)
		if (bv > 0 && av > math.MaxInt64-bv) || (bv < 0 && av < math.MinInt64-bv) {
			return ErrWraparound
		}
	case uint32:
		if any(result).(uint32) < any(a).(uint32) {
			return ErrWraparound
		}
	case uint64:
		if any(result).(uint64) < any(a).(uint64) {
			return ErrWraparound
		}
	}
	return nil
}

// checkSubOverflow detects subtraction overflow for all supported counter types.
func checkSubOverflow[T CounterInt](a, b, result T) error {
	switch any(a).(type) {
	case int32:
		av, bv := int64(any(a).(int32)), int64(any(b).(int32))
		diff := av - bv
		if diff > math.MaxInt32 || diff < math.MinInt32 {
			return ErrWraparound
		}
	case int64:
		av, bv := any(a).(int64), any(b).(int64)
		if (bv > 0 && av < math.MinInt64+bv) || (bv < 0 && av > math.MaxInt64+bv) {
			return ErrWraparound
		}
	case uint32:
		if any(result).(uint32) > any(a).(uint32) {
			return ErrWraparound
		}
	case uint64:
		if any(result).(uint64) > any(a).(uint64) {
			return ErrWraparound
		}
	}
	return nil
}

// checkMultiplyOverflow detects multiplication overflow.
func checkMultiplyOverflow[T CounterInt](a, b T) error {
	if a == 0 || b == 0 {
		return nil
	}
	switch any(a).(type) {
	case int32:
		av, bv := int64(any(a).(int32)), int64(any(b).(int32))
		product := av * bv
		if product > math.MaxInt32 || product < math.MinInt32 {
			return ErrWraparound
		}
	case int64:
		av, bv := any(a).(int64), any(b).(int64)
		result := av * bv
		if av != 0 && result/av != bv {
			return ErrWraparound
		}
	case uint32:
		av, bv := uint64(any(a).(uint32)), uint64(any(b).(uint32))
		product := av * bv
		if product > math.MaxUint32 {
			return ErrWraparound
		}
	case uint64:
		av, bv := any(a).(uint64), any(b).(uint64)
		result := av * bv
		if av != 0 && result/av != bv {
			return ErrWraparound
		}
	}
	return nil
}
