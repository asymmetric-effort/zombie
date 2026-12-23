package stats

import (
	"testing"
	"time"
)

func TestRateLimiterAllowsBurst(t *testing.T) {
	rl := NewRateLimiter(10)
	// Should allow at least the burst (10 tokens).
	allowed := 0
	for range 10 {
		if rl.Allow() {
			allowed++
		}
	}
	if allowed != 10 {
		t.Errorf("expected 10 allowed in burst, got %d", allowed)
	}
}

func TestRateLimiterDropsExcess(t *testing.T) {
	rl := NewRateLimiter(5)
	// Drain the bucket.
	for range 5 {
		rl.Allow()
	}
	// Next call should be denied.
	if rl.Allow() {
		t.Error("expected rate limiter to deny after burst is exhausted")
	}
}

func TestRateLimiterRefills(t *testing.T) {
	rl := NewRateLimiter(100)
	// Drain the bucket.
	for range 100 {
		rl.Allow()
	}
	if rl.Allow() {
		t.Error("expected denial immediately after drain")
	}
	// Wait for refill.
	time.Sleep(50 * time.Millisecond)
	if !rl.Allow() {
		t.Error("expected allow after refill time")
	}
}

func TestRateLimiterZeroRateAllowsAll(t *testing.T) {
	rl := NewRateLimiter(0)
	for range 100 {
		if !rl.Allow() {
			t.Error("zero rate should allow all messages")
		}
	}
}

func TestRateLimiterNegativeRateAllowsAll(t *testing.T) {
	rl := NewRateLimiter(-1)
	for range 100 {
		if !rl.Allow() {
			t.Error("negative rate should allow all messages")
		}
	}
}

func TestRateLimiterPerSocket(t *testing.T) {
	// Two independent limiters simulate per-socket rate limiting.
	rl1 := NewRateLimiter(5)
	rl2 := NewRateLimiter(5)

	// Drain rl1.
	for range 5 {
		rl1.Allow()
	}
	// rl1 should deny.
	if rl1.Allow() {
		t.Error("rl1 should deny after drain")
	}
	// rl2 should still allow.
	if !rl2.Allow() {
		t.Error("rl2 should still allow (independent limiter)")
	}
}
