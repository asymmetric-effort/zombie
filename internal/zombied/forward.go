package zombied

import (
	"errors"
	"sync"
	"time"
)

// Error values for forwarding.
var (
	// ErrForwarderClosed indicates the forwarder has been closed.
	ErrForwarderClosed = errors.New("forward: forwarder closed")

	// ErrRateLimited indicates a forwarding attempt was rate-limited.
	ErrRateLimited = errors.New("forward: rate limited")
)

// RateLimiter controls the rate of records accepted per function using a
// token-bucket algorithm.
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

// Allow reports whether a single record may proceed.
func (rl *RateLimiter) Allow() bool {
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

// ForwardConfig holds configuration for a log or stats forwarder.
type ForwardConfig struct {
	// RatePerSecond is the maximum forwards per second per function.
	RatePerSecond float64

	// Burst is the maximum burst size.
	Burst int
}

// Forwarder forwards function logs to zombie-logs and stats to zombie-stats,
// with per-function rate limits.
type Forwarder struct {
	mu       sync.Mutex
	writer   ForwardWriter
	config   ForwardConfig
	limiters map[string]*RateLimiter
	closed   bool
}

// NewForwarder creates a Forwarder that sends data through the given writer
// with the specified rate limit configuration.
func NewForwarder(writer ForwardWriter, cfg ForwardConfig) *Forwarder {
	return &Forwarder{
		writer:   writer,
		config:   cfg,
		limiters: make(map[string]*RateLimiter),
	}
}

// Forward sends data for the given function. It applies per-function rate
// limits and drops data that exceeds the rate.
func (f *Forwarder) Forward(funcID []byte, data []byte) error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return ErrForwarderClosed
	}

	fid := string(funcID)
	limiter, ok := f.limiters[fid]
	if !ok {
		limiter = NewRateLimiter(f.config.RatePerSecond, f.config.Burst)
		f.limiters[fid] = limiter
	}
	f.mu.Unlock()

	if !limiter.Allow() {
		return ErrRateLimited
	}

	return f.writer.Write(funcID, data)
}

// Close closes the forwarder and its underlying writer.
func (f *Forwarder) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	if f.writer != nil {
		return f.writer.Close()
	}
	return nil
}

// IsClosed reports whether the forwarder has been closed.
func (f *Forwarder) IsClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

// mockForwardWriter is a ForwardWriter for testing.
type mockForwardWriter struct {
	mu      sync.Mutex
	writes  []forwardWriteRecord
	closed  bool
	failErr error
}

type forwardWriteRecord struct {
	funcID []byte
	data   []byte
}

func newMockForwardWriter() *mockForwardWriter {
	return &mockForwardWriter{}
}

func (m *mockForwardWriter) Write(funcID []byte, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	m.writes = append(m.writes, forwardWriteRecord{
		funcID: append([]byte(nil), funcID...),
		data:   append([]byte(nil), data...),
	})
	return nil
}

func (m *mockForwardWriter) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}

func (m *mockForwardWriter) writeCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.writes)
}
