package zombied

import (
	"errors"
	"sync"
	"time"
)

// Error values for retry logic.
var (
	// ErrRetriesExhausted indicates all retry attempts have been used.
	ErrRetriesExhausted = errors.New("retry: all retries exhausted")

	// ErrNotRetryable indicates the failure is not eligible for retry
	// (e.g., runtime exceeded or the function returned an error result).
	ErrNotRetryable = errors.New("retry: not retryable")
)

// FailureKind classifies why a replica stopped.
type FailureKind int

const (
	// FailureCrash indicates the replica stopped without producing a result
	// (crash, panic, or unexpected exit).
	FailureCrash FailureKind = iota

	// FailureRuntimeExceeded indicates the replica was killed because it
	// exceeded its maximum runtime. This is never retried.
	FailureRuntimeExceeded

	// FailureResult indicates the function returned an error as its result.
	// This is NOT retried — an error result is a valid response.
	FailureResult
)

// RetryPolicy holds the retry configuration for a function.
type RetryPolicy struct {
	// MaxRetries is the maximum number of retry attempts.
	MaxRetries int

	// RetryDelay is the base delay between retries.
	RetryDelay time.Duration

	// MaxTotalTime is the maximum total time for all attempts.
	MaxTotalTime time.Duration
}

// ErrPartialResponse indicates a retry is not allowed because a partial
// response has already been sent to the caller.
var ErrPartialResponse = errors.New("retry: partial response already sent")

// RetryState tracks the retry state of a single request.
type RetryState struct {
	mu        sync.Mutex
	policy    RetryPolicy
	attempts  int
	startTime time.Time
	failed    bool
	kind      FailureKind

	// PartialResponseSent is set to true when the first response frame
	// is written to the outbound socket. Once set, retries are forbidden
	// because the caller has already received partial data.
	PartialResponseSent bool
}

// NewRetryState creates a RetryState with the given policy.
func NewRetryState(policy RetryPolicy) *RetryState {
	return &RetryState{
		policy:    policy,
		startTime: time.Now(),
	}
}

// newRetryStateWithClock creates a RetryState with a specified start time
// for testing.
func newRetryStateWithClock(policy RetryPolicy, now time.Time) *RetryState {
	return &RetryState{
		policy:    policy,
		startTime: now,
	}
}

// ShouldRetry determines whether a failed request should be retried.
// It returns nil if the request should be retried, or an error explaining
// why not.
//
// Rules:
// - A crash is retried in a new container (unless runtime exceeded).
// - An error returned by the function is NOT retried — it is a result.
// - Runtime exceeded is NEVER retried.
// - Retries are limited by count and total time.
func (rs *RetryState) ShouldRetry(kind FailureKind) error {
	rs.mu.Lock()
	defer rs.mu.Unlock()

	rs.kind = kind

	// If a partial response has already been sent, retrying would corrupt
	// the stream. Never retry in this case.
	if rs.PartialResponseSent {
		rs.failed = true
		return ErrPartialResponse
	}

	// Runtime exceeded is never retried.
	if kind == FailureRuntimeExceeded {
		rs.failed = true
		return ErrNotRetryable
	}

	// A function-returned error is a result, not a failure to retry.
	if kind == FailureResult {
		return ErrNotRetryable
	}

	// Only crashes are retried.
	if kind != FailureCrash {
		return ErrNotRetryable
	}

	// Check retry count.
	if rs.attempts >= rs.policy.MaxRetries {
		rs.failed = true
		return ErrRetriesExhausted
	}

	// Check total time limit.
	if rs.policy.MaxTotalTime > 0 {
		elapsed := time.Since(rs.startTime)
		if elapsed >= rs.policy.MaxTotalTime {
			rs.failed = true
			return ErrRetriesExhausted
		}
	}

	rs.attempts++
	return nil
}

// Attempts returns the number of retry attempts made.
func (rs *RetryState) Attempts() int {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.attempts
}

// IsFailed reports whether the request has permanently failed.
func (rs *RetryState) IsFailed() bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.failed
}

// LastFailureKind returns the kind of the last failure.
func (rs *RetryState) LastFailureKind() FailureKind {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.kind
}

// RetryDelay returns the delay to wait before the next retry.
func (rs *RetryState) RetryDelay() time.Duration {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.policy.RetryDelay
}

// RetryManager coordinates retries across all in-flight requests.
type RetryManager struct {
	mu     sync.Mutex
	states map[string]*RetryState
}

// NewRetryManager creates a RetryManager.
func NewRetryManager() *RetryManager {
	return &RetryManager{
		states: make(map[string]*RetryState),
	}
}

// Register creates a RetryState for a message ID.
func (rm *RetryManager) Register(messageID [16]byte, policy RetryPolicy) *RetryState {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rs := NewRetryState(policy)
	rm.states[string(messageID[:])] = rs
	return rs
}

// Get returns the RetryState for a message ID.
func (rm *RetryManager) Get(messageID [16]byte) (*RetryState, bool) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rs, ok := rm.states[string(messageID[:])]
	return rs, ok
}

// Remove removes and returns the RetryState for a message ID.
func (rm *RetryManager) Remove(messageID [16]byte) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	delete(rm.states, string(messageID[:]))
}

// Count returns the number of tracked retry states.
func (rm *RetryManager) Count() int {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return len(rm.states)
}
