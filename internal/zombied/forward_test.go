package zombied

import (
	"errors"
	"testing"
	"time"
)

// TestForwarderForward verifies basic forwarding.
func TestForwarderForward(t *testing.T) {
	w := newMockForwardWriter()
	f := NewForwarder(w, ForwardConfig{
		RatePerSecond: 1000,
		Burst:         100,
	})

	err := f.Forward([]byte("func-a"), []byte("log data"))
	if err != nil {
		t.Fatalf("Forward() = %v", err)
	}

	if w.writeCount() != 1 {
		t.Errorf("write count = %d, want 1", w.writeCount())
	}
}

// TestForwarderRateLimited verifies that excess data is rate-limited.
func TestForwarderRateLimited(t *testing.T) {
	w := newMockForwardWriter()
	f := NewForwarder(w, ForwardConfig{
		RatePerSecond: 1,
		Burst:         2,
	})

	// First two should succeed (burst of 2).
	if err := f.Forward([]byte("func-a"), []byte("1")); err != nil {
		t.Fatalf("Forward 1: %v", err)
	}
	if err := f.Forward([]byte("func-a"), []byte("2")); err != nil {
		t.Fatalf("Forward 2: %v", err)
	}

	// Third should be rate-limited.
	err := f.Forward([]byte("func-a"), []byte("3"))
	if !errors.Is(err, ErrRateLimited) {
		t.Errorf("Forward 3: %v, want ErrRateLimited", err)
	}
}

// TestForwarderPerFunctionLimits verifies per-function rate limits.
func TestForwarderPerFunctionLimits(t *testing.T) {
	w := newMockForwardWriter()
	f := NewForwarder(w, ForwardConfig{
		RatePerSecond: 1,
		Burst:         1,
	})

	// Each function gets its own limiter.
	if err := f.Forward([]byte("func-a"), []byte("a")); err != nil {
		t.Fatalf("Forward func-a: %v", err)
	}
	if err := f.Forward([]byte("func-b"), []byte("b")); err != nil {
		t.Fatalf("Forward func-b: %v", err)
	}

	// func-a should be rate-limited now.
	err := f.Forward([]byte("func-a"), []byte("a2"))
	if !errors.Is(err, ErrRateLimited) {
		t.Errorf("Forward func-a again: %v, want ErrRateLimited", err)
	}

	// func-b should also be rate-limited.
	err = f.Forward([]byte("func-b"), []byte("b2"))
	if !errors.Is(err, ErrRateLimited) {
		t.Errorf("Forward func-b again: %v, want ErrRateLimited", err)
	}
}

// TestForwarderClose verifies that Close prevents further writes.
func TestForwarderClose(t *testing.T) {
	w := newMockForwardWriter()
	f := NewForwarder(w, ForwardConfig{
		RatePerSecond: 1000,
		Burst:         100,
	})

	if err := f.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}

	if !f.IsClosed() {
		t.Error("IsClosed() = false after Close()")
	}

	err := f.Forward([]byte("func-a"), []byte("data"))
	if !errors.Is(err, ErrForwarderClosed) {
		t.Errorf("Forward after Close = %v, want ErrForwarderClosed", err)
	}
}

// TestForwarderWriterError verifies that writer errors are propagated.
func TestForwarderWriterError(t *testing.T) {
	w := newMockForwardWriter()
	w.failErr = errors.New("write failed")
	f := NewForwarder(w, ForwardConfig{
		RatePerSecond: 1000,
		Burst:         100,
	})

	err := f.Forward([]byte("func-a"), []byte("data"))
	if err == nil {
		t.Error("Forward() should return error when writer fails")
	}
}

// TestRateLimiterAllow verifies the token bucket allows up to burst.
func TestRateLimiterAllow(t *testing.T) {
	rl := NewRateLimiter(10, 3)

	for i := 0; i < 3; i++ {
		if !rl.Allow() {
			t.Errorf("Allow() %d = false, want true", i)
		}
	}
	if rl.Allow() {
		t.Error("Allow() should be false after burst exhausted")
	}
}

// TestRateLimiterRefill verifies tokens refill over time.
func TestRateLimiterRefill(t *testing.T) {
	rl := NewRateLimiter(100, 1)

	if !rl.Allow() {
		t.Fatal("first Allow() = false")
	}
	if rl.Allow() {
		t.Fatal("second Allow() should be false immediately")
	}

	// Wait for refill.
	time.Sleep(50 * time.Millisecond)

	if !rl.Allow() {
		t.Error("Allow() after refill = false, want true")
	}
}

// TestMockForwardWriterClose verifies mock writer tracks close.
func TestMockForwardWriterClose(t *testing.T) {
	w := newMockForwardWriter()
	if err := w.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if !w.closed {
		t.Error("closed = false after Close()")
	}
}

// TestForwarderCloseNilWriter verifies Close with nil writer.
func TestForwarderCloseNilWriter(t *testing.T) {
	f := NewForwarder(nil, ForwardConfig{})
	if err := f.Close(); err != nil {
		t.Errorf("Close(nil writer) = %v", err)
	}
}
