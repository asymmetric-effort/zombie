package logs

import (
	"testing"
	"time"
)

// TestRateLimiterAllow verifies that Allow consumes a token.
func TestRateLimiterAllow(t *testing.T) {
	rl := NewRateLimiter(100, 10)
	for i := 0; i < 10; i++ {
		if !rl.Allow() {
			t.Fatalf("expected Allow to succeed on call %d", i)
		}
	}
	// Burst exhausted.
	if rl.Allow() {
		t.Fatal("expected Allow to fail after burst exhausted")
	}
}

// TestRateLimiterAllowN verifies that AllowN checks for sufficient tokens.
func TestRateLimiterAllowN(t *testing.T) {
	rl := NewRateLimiter(100, 5)
	if !rl.AllowN(3) {
		t.Fatal("expected AllowN(3) to succeed with 5 tokens")
	}
	if rl.AllowN(3) {
		t.Fatal("expected AllowN(3) to fail with only 2 tokens remaining")
	}
	if !rl.AllowN(2) {
		t.Fatal("expected AllowN(2) to succeed with 2 tokens remaining")
	}
}

// TestRateLimiterRefill verifies that tokens refill over time.
func TestRateLimiterRefill(t *testing.T) {
	rl := NewRateLimiter(1000, 1)
	if !rl.Allow() {
		t.Fatal("expected first Allow to succeed")
	}
	if rl.Allow() {
		t.Fatal("expected Allow to fail immediately after drain")
	}

	// Advance time by manipulating lastTime (white-box test).
	rl.mu.Lock()
	rl.lastTime = rl.lastTime.Add(-10 * time.Millisecond)
	rl.mu.Unlock()

	// At 1000/s, 10ms should refill ~10 tokens (capped at burst=1).
	if !rl.Allow() {
		t.Fatal("expected Allow to succeed after refill period")
	}
}

// TestRateLimiterBurstCap verifies that tokens never exceed the burst.
func TestRateLimiterBurstCap(t *testing.T) {
	rl := NewRateLimiter(10000, 3)
	// Advance time significantly.
	rl.mu.Lock()
	rl.lastTime = rl.lastTime.Add(-10 * time.Second)
	rl.mu.Unlock()

	// Should have at most 3 tokens (burst cap).
	if rl.AllowN(4) {
		t.Fatal("expected AllowN(4) to fail when burst is 3")
	}
	if !rl.AllowN(3) {
		t.Fatal("expected AllowN(3) to succeed when burst is 3")
	}
}

// TestRateLimiterIndependence verifies two limiters are independent.
func TestRateLimiterIndependence(t *testing.T) {
	rl1 := NewRateLimiter(100, 2)
	rl2 := NewRateLimiter(100, 2)

	// Drain rl1.
	rl1.AllowN(2)
	if rl1.Allow() {
		t.Fatal("rl1 should be drained")
	}

	// rl2 should still have tokens.
	if !rl2.Allow() {
		t.Fatal("rl2 should still have tokens")
	}
}
