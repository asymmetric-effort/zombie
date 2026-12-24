package edge

import (
	"sync"
	"time"
)

// RateLimiter enforces per-function rate limits using a token bucket algorithm.
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[[16]byte]*tokenBucket
	configs map[[16]byte]*FunctionConfig
	now     func() time.Time
}

type tokenBucket struct {
	rate, capacity, tokens float64
	lastRefill             time.Time
}

// NewRateLimiter creates a RateLimiter.
func NewRateLimiter() *RateLimiter {
	return &RateLimiter{buckets: make(map[[16]byte]*tokenBucket), configs: make(map[[16]byte]*FunctionConfig), now: time.Now}
}

// Configure sets the rate limit for a function.
func (rl *RateLimiter) Configure(funcID [16]byte, cfg *FunctionConfig) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.configs[funcID] = cfg
	if cfg.RateLimit > 0 {
		rl.buckets[funcID] = &tokenBucket{rate: cfg.RateLimit, capacity: cfg.RateLimit, tokens: cfg.RateLimit, lastRefill: rl.now()}
	} else {
		delete(rl.buckets, funcID)
	}
}

// Allow checks whether a request should be allowed.
func (rl *RateLimiter) Allow(funcID [16]byte) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	bucket, ok := rl.buckets[funcID]
	if !ok {
		return true
	}
	bucket.refill(rl.now())
	if bucket.tokens >= 1.0 {
		bucket.tokens -= 1.0
		return true
	}
	return false
}

// CheckSize checks whether the request body size is within limits.
func (rl *RateLimiter) CheckSize(funcID [16]byte, bodySize uint64) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	cfg, ok := rl.configs[funcID]
	if !ok {
		return true
	}
	maxSize := cfg.MaxRequestSize
	if maxSize == 0 {
		maxSize = cfg.MemoryLimit
	}
	if maxSize == 0 {
		return true
	}
	return bodySize <= maxSize
}

// Remove removes the rate limit for a function.
func (rl *RateLimiter) Remove(funcID [16]byte) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.buckets, funcID)
	delete(rl.configs, funcID)
}

func (b *tokenBucket) refill(now time.Time) {
	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed <= 0 {
		return
	}
	b.tokens += elapsed * b.rate
	if b.tokens > b.capacity {
		b.tokens = b.capacity
	}
	b.lastRefill = now
}

// BucketCount returns the number of configured rate limit buckets.
func (rl *RateLimiter) BucketCount() int { rl.mu.Lock(); defer rl.mu.Unlock(); return len(rl.buckets) }

// TokensRemaining returns remaining tokens for a function (-1 if unlimited).
func (rl *RateLimiter) TokensRemaining(funcID [16]byte) float64 {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	bucket, ok := rl.buckets[funcID]
	if !ok {
		return -1
	}
	bucket.refill(rl.now())
	return bucket.tokens
}
