// Package logs implements the zombie-logs log collection service.
package logs

import (
	"sync"
	"time"
)

// RateLimiter controls the rate of log records accepted per socket using a
// token-bucket algorithm. Each socket gets its own RateLimiter so limits
// are enforced independently.
type RateLimiter struct {
	mu       sync.Mutex
	tokens   float64
	max      float64
	rate     float64 // tokens per second
	lastTime time.Time
}

// NewRateLimiter creates a RateLimiter that allows rate records per second
// with a burst size of burst.
func NewRateLimiter(rate float64, burst int) *RateLimiter {
	return &RateLimiter{
		tokens:   float64(burst),
		max:      float64(burst),
		rate:     rate,
		lastTime: time.Now(),
	}
}

// Allow reports whether a single record may proceed. It consumes one token
// if available, returning true. If the bucket is empty it returns false.
func (rl *RateLimiter) Allow() bool {
	return rl.AllowN(1)
}

// AllowN reports whether n records may proceed. It consumes n tokens if
// available, returning true. If fewer than n tokens are available it
// returns false without consuming any.
func (rl *RateLimiter) AllowN(n int) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(rl.lastTime).Seconds()
	rl.lastTime = now

	rl.tokens += elapsed * rl.rate
	if rl.tokens > rl.max {
		rl.tokens = rl.max
	}

	requested := float64(n)
	if rl.tokens < requested {
		return false
	}
	rl.tokens -= requested
	return true
}
