package cron

import (
	"errors"
	"sync"
	"time"
)

// Errors returned by retry operations.
var (
	// ErrRetriesDisabled is returned when retries are not enabled for a
	// function's schedule.
	ErrRetriesDisabled = errors.New("cron: retries disabled for this schedule")

	// ErrRetriesExhausted is returned when no retries remain.
	ErrRetriesExhausted = errors.New("cron: retries exhausted")

	// ErrFunctionLocked is returned when the function lock prevents a retry.
	ErrFunctionLocked = errors.New("cron: function is locked")
)

// RetryPolicy holds the retry configuration for a function schedule.
type RetryPolicy struct {
	// Enabled indicates whether retries are enabled.
	Enabled bool

	// MaxRetries is the maximum number of retry attempts.
	MaxRetries uint32

	// Interval is the delay between retries.
	Interval time.Duration
}

// RetryTracker tracks retry attempts for scheduled invocations.
type RetryTracker struct {
	mu      sync.Mutex
	entries map[ClaimKey]*retryEntry
	now     func() time.Time
}

// retryEntry tracks the retry state for a single invocation.
type retryEntry struct {
	policy       RetryPolicy
	currentTry   uint32
	lastTryAt    time.Time
	exhausted    bool
	markedFailed bool
}

// NewRetryTracker creates a retry tracker.
func NewRetryTracker() *RetryTracker {
	return &RetryTracker{
		entries: make(map[ClaimKey]*retryEntry),
		now:     time.Now,
	}
}

// Register registers an invocation for retry tracking with its policy.
func (rt *RetryTracker) Register(key ClaimKey, policy RetryPolicy) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	rt.entries[key] = &retryEntry{
		policy: policy,
	}
}

// NextRetry determines whether a retry is available and returns the retry
// number. It records the retry attempt. Returns the retry number and an
// error if no retry is available.
func (rt *RetryTracker) NextRetry(key ClaimKey) (uint32, error) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	entry, ok := rt.entries[key]
	if !ok {
		return 0, ErrRetriesDisabled
	}

	if !entry.policy.Enabled {
		return 0, ErrRetriesDisabled
	}

	if entry.exhausted {
		return 0, ErrRetriesExhausted
	}

	if entry.currentTry >= entry.policy.MaxRetries {
		entry.exhausted = true
		return 0, ErrRetriesExhausted
	}

	entry.currentTry++
	entry.lastTryAt = rt.now()
	return entry.currentTry, nil
}

// ReadyForRetry reports whether enough time has elapsed since the last
// retry attempt for the given invocation.
func (rt *RetryTracker) ReadyForRetry(key ClaimKey) bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	entry, ok := rt.entries[key]
	if !ok {
		return false
	}

	if !entry.policy.Enabled {
		return false
	}

	if entry.exhausted {
		return false
	}

	if entry.lastTryAt.IsZero() {
		return true
	}

	return rt.now().After(entry.lastTryAt.Add(entry.policy.Interval))
}

// MarkExhausted marks retries as exhausted and the invocation as failed.
func (rt *RetryTracker) MarkExhausted(key ClaimKey) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	entry, ok := rt.entries[key]
	if !ok {
		return
	}
	entry.exhausted = true
	entry.markedFailed = true
}

// IsExhausted reports whether retries are exhausted for the given invocation.
func (rt *RetryTracker) IsExhausted(key ClaimKey) bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	entry, ok := rt.entries[key]
	if !ok {
		return false
	}
	return entry.exhausted
}

// CurrentRetry returns the current retry number for the given invocation.
func (rt *RetryTracker) CurrentRetry(key ClaimKey) uint32 {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	entry, ok := rt.entries[key]
	if !ok {
		return 0
	}
	return entry.currentTry
}

// Unregister removes an invocation from retry tracking.
func (rt *RetryTracker) Unregister(key ClaimKey) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	delete(rt.entries, key)
}

// TrackedCount returns the number of invocations being tracked for retries.
func (rt *RetryTracker) TrackedCount() int {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return len(rt.entries)
}

// ShouldRetry determines whether a failed invocation should be retried
// based on its retry policy and current state.
func ShouldRetry(policy RetryPolicy, currentRetry uint32) bool {
	if !policy.Enabled {
		return false
	}
	return currentRetry < policy.MaxRetries
}
