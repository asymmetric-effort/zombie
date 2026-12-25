package stats

import (
	"math"
	"testing"
)

// --- Key tests ---

func TestCreateKeyInt32(t *testing.T) {
	defer Reset()
	k := CreateKey[int32]([]byte("latency"))
	if string(k.Name()) != "latency" {
		t.Errorf("expected 'latency', got %q", k.Name())
	}
}

func TestKeyEmitInt64(t *testing.T) {
	defer Reset()
	k := CreateKey[int64]([]byte("count"))
	k.Emit(42)
	if EntryCount() != 1 {
		t.Fatalf("expected 1 entry, got %d", EntryCount())
	}
}

func TestKeyEmitFloat64(t *testing.T) {
	defer Reset()
	k := CreateKey[float64]([]byte("ratio"))
	k.Emit(3.14)
	if EntryCount() != 1 {
		t.Fatalf("expected 1 entry, got %d", EntryCount())
	}
}

func TestKeyEmitBool(t *testing.T) {
	defer Reset()
	k := CreateKey[bool]([]byte("ready"))
	k.Emit(true)
	if EntryCount() != 1 {
		t.Fatalf("expected 1 entry, got %d", EntryCount())
	}
}

func TestKeyEmitUint32(t *testing.T) {
	defer Reset()
	k := CreateKey[uint32]([]byte("size"))
	k.Emit(100)
	if EntryCount() != 1 {
		t.Fatalf("expected 1 entry, got %d", EntryCount())
	}
}

func TestKeyNameIsCopied(t *testing.T) {
	defer Reset()
	name := []byte("original")
	k := CreateKey[int32](name)
	name[0] = 'X' // Mutate original.
	if string(k.Name()) != "original" {
		t.Error("key name should not be affected by mutation of original slice")
	}
}

// --- Counter tests ---

func TestCreateCounterInt32(t *testing.T) {
	c := CreateCounter[int32]([]byte("requests"))
	if string(c.Name()) != "requests" {
		t.Errorf("expected 'requests', got %q", c.Name())
	}
	if c.Peek() != 0 {
		t.Errorf("expected 0, got %d", c.Peek())
	}
}

func TestCounterIncrement(t *testing.T) {
	c := CreateCounter[int64]([]byte("c"))
	if err := c.Increment(); err != nil {
		t.Fatal(err)
	}
	if c.Peek() != 1 {
		t.Errorf("expected 1, got %d", c.Peek())
	}
}

func TestCounterDecrement(t *testing.T) {
	c := CreateCounter[int64]([]byte("c"))
	if err := c.Increment(); err != nil {
		t.Fatal(err)
	}
	if err := c.Decrement(); err != nil {
		t.Fatal(err)
	}
	if c.Peek() != 0 {
		t.Errorf("expected 0, got %d", c.Peek())
	}
}

func TestCounterAdd(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(10); err != nil {
		t.Fatal(err)
	}
	if c.Peek() != 10 {
		t.Errorf("expected 10, got %d", c.Peek())
	}
}

func TestCounterSubtract(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(20); err != nil {
		t.Fatal(err)
	}
	if err := c.Subtract(5); err != nil {
		t.Fatal(err)
	}
	if c.Peek() != 15 {
		t.Errorf("expected 15, got %d", c.Peek())
	}
}

func TestCounterMultiply(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(5); err != nil {
		t.Fatal(err)
	}
	if err := c.Multiply(3); err != nil {
		t.Fatal(err)
	}
	if c.Peek() != 15 {
		t.Errorf("expected 15, got %d", c.Peek())
	}
}

func TestCounterDivide(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(20); err != nil {
		t.Fatal(err)
	}
	if err := c.Divide(4); err != nil {
		t.Fatal(err)
	}
	if c.Peek() != 5 {
		t.Errorf("expected 5, got %d", c.Peek())
	}
}

func TestCounterDivideByZero(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(10); err != nil {
		t.Fatal(err)
	}
	err := c.Divide(0)
	if err != ErrDivideByZero {
		t.Errorf("expected ErrDivideByZero, got %v", err)
	}
}

func TestCounterMultiplyByZero(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(10); err != nil {
		t.Fatal(err)
	}
	if err := c.Multiply(0); err != nil {
		t.Fatal(err)
	}
	if c.Peek() != 0 {
		t.Errorf("expected 0, got %d", c.Peek())
	}
}

func TestCounterPeek(t *testing.T) {
	c := CreateCounter[uint64]([]byte("c"))
	if err := c.Add(42); err != nil {
		t.Fatal(err)
	}
	if c.Peek() != 42 {
		t.Errorf("expected 42, got %d", c.Peek())
	}
}

// --- Overflow tests ---

func TestInt32AddOverflow(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(math.MaxInt32); err != nil {
		t.Fatal(err)
	}
	err := c.Increment()
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestInt32SubtractUnderflow(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(math.MinInt32); err != nil {
		t.Fatal(err)
	}
	err := c.Decrement()
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestInt64AddOverflow(t *testing.T) {
	c := CreateCounter[int64]([]byte("c"))
	if err := c.Add(math.MaxInt64); err != nil {
		t.Fatal(err)
	}
	err := c.Increment()
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestInt64SubtractUnderflow(t *testing.T) {
	c := CreateCounter[int64]([]byte("c"))
	if err := c.Add(math.MinInt64); err != nil {
		t.Fatal(err)
	}
	err := c.Decrement()
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestUint32AddOverflow(t *testing.T) {
	c := CreateCounter[uint32]([]byte("c"))
	if err := c.Add(math.MaxUint32); err != nil {
		t.Fatal(err)
	}
	err := c.Increment()
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestUint32SubtractUnderflow(t *testing.T) {
	c := CreateCounter[uint32]([]byte("c"))
	err := c.Decrement()
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestUint64AddOverflow(t *testing.T) {
	c := CreateCounter[uint64]([]byte("c"))
	if err := c.Add(math.MaxUint64); err != nil {
		t.Fatal(err)
	}
	err := c.Increment()
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestUint64SubtractUnderflow(t *testing.T) {
	c := CreateCounter[uint64]([]byte("c"))
	err := c.Decrement()
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestInt32MultiplyOverflow(t *testing.T) {
	c := CreateCounter[int32]([]byte("c"))
	if err := c.Add(math.MaxInt32); err != nil {
		t.Fatal(err)
	}
	err := c.Multiply(2)
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestInt64MultiplyOverflow(t *testing.T) {
	c := CreateCounter[int64]([]byte("c"))
	if err := c.Add(math.MaxInt64); err != nil {
		t.Fatal(err)
	}
	err := c.Multiply(2)
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestUint32MultiplyOverflow(t *testing.T) {
	c := CreateCounter[uint32]([]byte("c"))
	if err := c.Add(math.MaxUint32); err != nil {
		t.Fatal(err)
	}
	err := c.Multiply(2)
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

func TestUint64MultiplyOverflow(t *testing.T) {
	c := CreateCounter[uint64]([]byte("c"))
	if err := c.Add(math.MaxUint64); err != nil {
		t.Fatal(err)
	}
	err := c.Multiply(2)
	if err != ErrWraparound {
		t.Errorf("expected ErrWraparound, got %v", err)
	}
}

// --- Flush tests ---

func TestFlush(t *testing.T) {
	defer Reset()
	k := CreateKey[int64]([]byte("metric"))
	k.Emit(100)
	k.Emit(200)

	Flush()

	if EntryCount() != 0 {
		t.Error("entries should be cleared after Flush")
	}

	batches := DrainFlushChannel()
	if len(batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(batches))
	}
	if len(batches[0]) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(batches[0]))
	}
}

func TestFlushEmpty(t *testing.T) {
	defer Reset()
	Flush() // Should not panic.

	batches := DrainFlushChannel()
	if len(batches) != 0 {
		t.Errorf("expected 0 batches, got %d", len(batches))
	}
}

func TestCounterEmit(t *testing.T) {
	defer Reset()
	c := CreateCounter[int32]([]byte("hits"))
	_ = c.Add(5)
	c.emit()

	if EntryCount() != 1 {
		t.Fatalf("expected 1 entry, got %d", EntryCount())
	}
}

func TestCounterNameIsCopied(t *testing.T) {
	name := []byte("original")
	c := CreateCounter[int32](name)
	name[0] = 'X'
	if string(c.Name()) != "original" {
		t.Error("counter name should not be affected by mutation of original slice")
	}
}

func TestResetClearsEntries(t *testing.T) {
	k := CreateKey[int32]([]byte("x"))
	k.Emit(1)
	Reset()
	if EntryCount() != 0 {
		t.Error("expected 0 after Reset")
	}
}

func TestCounterDivideByZeroUint64(t *testing.T) {
	c := CreateCounter[uint64]([]byte("c"))
	_ = c.Add(10)
	err := c.Divide(0)
	if err != ErrDivideByZero {
		t.Errorf("expected ErrDivideByZero, got %v", err)
	}
}

func TestCounterDivideByZeroInt64(t *testing.T) {
	c := CreateCounter[int64]([]byte("c"))
	_ = c.Add(10)
	err := c.Divide(0)
	if err != ErrDivideByZero {
		t.Errorf("expected ErrDivideByZero, got %v", err)
	}
}

func TestFlushAndWaitBlocks(t *testing.T) {
	defer Reset()

	k := CreateKey[int64]([]byte("blocking"))
	k.Emit(999)

	done := make(chan struct{})
	go func() {
		FlushAndWait()
		close(done)
	}()

	// FlushAndWait should block until someone reads from flushCh.
	batch := <-flushCh
	if len(batch) != 1 {
		t.Errorf("expected 1 entry, got %d", len(batch))
	}

	// Now FlushAndWait should complete.
	<-done
}

func TestFlushAndWaitEmpty(t *testing.T) {
	defer Reset()
	// FlushAndWait with no entries should return immediately.
	FlushAndWait()
}
