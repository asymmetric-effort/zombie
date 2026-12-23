package stats

import (
	"sync"
	"time"
)

// RateLimiter implements a token-bucket rate limiter with a configurable
// per-second rate. Each socket has its own RateLimiter instance.
type RateLimiter struct {
	mu       sync.Mutex
	rate     float64   // tokens per second
	tokens   float64   // current token count
	max      float64   // bucket size (burst)
	lastTime time.Time // last refill time
}

// NewRateLimiter creates a RateLimiter that allows rate messages per second.
// A rate of zero or negative disables the limiter (all messages are allowed).
func NewRateLimiter(rate float64) *RateLimiter {
	burst := rate
	if burst < 1 {
		burst = 1
	}
	return &RateLimiter{
		rate:     rate,
		tokens:   burst,
		max:      burst,
		lastTime: time.Now(),
	}
}

// Allow reports whether one message may proceed. It consumes one token if
// available and returns true; otherwise it returns false.
func (rl *RateLimiter) Allow() bool {
	if rl.rate <= 0 {
		return true
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(rl.lastTime).Seconds()
	rl.lastTime = now
	rl.tokens += elapsed * rl.rate
	if rl.tokens > rl.max {
		rl.tokens = rl.max
	}
	if rl.tokens < 1 {
		return false
	}
	rl.tokens--
	return true
}
