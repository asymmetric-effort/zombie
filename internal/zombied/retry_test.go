package zombied

import (
	"errors"
	"testing"
	"time"
)

// TestRetryStateCrashRetried verifies that a crash is retried.
func TestRetryStateCrashRetried(t *testing.T) {
	rs := NewRetryState(RetryPolicy{
		MaxRetries: 3,
	})

	err := rs.ShouldRetry(FailureCrash)
	if err != nil {
		t.Errorf("ShouldRetry(Crash) = %v, want nil", err)
	}
	if rs.Attempts() != 1 {
		t.Errorf("Attempts() = %d, want 1", rs.Attempts())
	}
}

// TestRetryStateRuntimeExceededNotRetried verifies that runtime exceeded is never retried.
func TestRetryStateRuntimeExceededNotRetried(t *testing.T) {
	rs := NewRetryState(RetryPolicy{
		MaxRetries: 10,
	})

	err := rs.ShouldRetry(FailureRuntimeExceeded)
	if !errors.Is(err, ErrNotRetryable) {
		t.Errorf("ShouldRetry(RuntimeExceeded) = %v, want ErrNotRetryable", err)
	}
}

// TestRetryStateResultNotRetried verifies that a function-returned error is not retried.
func TestRetryStateResultNotRetried(t *testing.T) {
	rs := NewRetryState(RetryPolicy{
		MaxRetries: 10,
	})

	err := rs.ShouldRetry(FailureResult)
	if !errors.Is(err, ErrNotRetryable) {
		t.Errorf("ShouldRetry(Result) = %v, want ErrNotRetryable", err)
	}
}

// TestRetryStateExhausted verifies retries stop after MaxRetries.
func TestRetryStateExhausted(t *testing.T) {
	rs := NewRetryState(RetryPolicy{
		MaxRetries: 2,
	})

	if err := rs.ShouldRetry(FailureCrash); err != nil {
		t.Fatalf("retry 1: %v", err)
	}
	if err := rs.ShouldRetry(FailureCrash); err != nil {
		t.Fatalf("retry 2: %v", err)
	}

	err := rs.ShouldRetry(FailureCrash)
	if !errors.Is(err, ErrRetriesExhausted) {
		t.Errorf("retry 3: %v, want ErrRetriesExhausted", err)
	}
	if !rs.IsFailed() {
		t.Error("IsFailed() = false after exhaustion")
	}
}

// TestRetryStateTimeLimitExceeded verifies retries stop after MaxTotalTime.
func TestRetryStateTimeLimitExceeded(t *testing.T) {
	now := time.Now().Add(-2 * time.Second)
	rs := newRetryStateWithClock(RetryPolicy{
		MaxRetries:   10,
		MaxTotalTime: 1 * time.Second,
	}, now)

	err := rs.ShouldRetry(FailureCrash)
	if !errors.Is(err, ErrRetriesExhausted) {
		t.Errorf("ShouldRetry() = %v, want ErrRetriesExhausted (time limit)", err)
	}
}

// TestRetryStateZeroRetries verifies that MaxRetries=0 means no retries.
func TestRetryStateZeroRetries(t *testing.T) {
	rs := NewRetryState(RetryPolicy{
		MaxRetries: 0,
	})

	err := rs.ShouldRetry(FailureCrash)
	if !errors.Is(err, ErrRetriesExhausted) {
		t.Errorf("ShouldRetry() with 0 retries = %v, want ErrRetriesExhausted", err)
	}
}

// TestRetryStateLastFailureKind verifies the last failure kind tracking.
func TestRetryStateLastFailureKind(t *testing.T) {
	rs := NewRetryState(RetryPolicy{MaxRetries: 5})

	_ = rs.ShouldRetry(FailureCrash)
	if rs.LastFailureKind() != FailureCrash {
		t.Errorf("LastFailureKind() = %d, want FailureCrash", rs.LastFailureKind())
	}

	_ = rs.ShouldRetry(FailureRuntimeExceeded)
	if rs.LastFailureKind() != FailureRuntimeExceeded {
		t.Errorf("LastFailureKind() = %d, want FailureRuntimeExceeded", rs.LastFailureKind())
	}
}

// TestRetryStateRetryDelay verifies the retry delay.
func TestRetryStateRetryDelay(t *testing.T) {
	rs := NewRetryState(RetryPolicy{
		MaxRetries: 3,
		RetryDelay: 500 * time.Millisecond,
	})

	if rs.RetryDelay() != 500*time.Millisecond {
		t.Errorf("RetryDelay() = %v, want 500ms", rs.RetryDelay())
	}
}

// TestRetryManagerRegisterGetRemove verifies basic retry manager operations.
func TestRetryManagerRegisterGetRemove(t *testing.T) {
	rm := NewRetryManager()
	id := [16]byte{1, 2, 3}

	rs := rm.Register(id, RetryPolicy{MaxRetries: 3})
	if rs == nil {
		t.Fatal("Register() returned nil")
	}
	if rm.Count() != 1 {
		t.Errorf("Count() = %d, want 1", rm.Count())
	}

	got, ok := rm.Get(id)
	if !ok || got != rs {
		t.Error("Get() failed")
	}

	rm.Remove(id)
	if rm.Count() != 0 {
		t.Errorf("Count() after Remove = %d, want 0", rm.Count())
	}
}

// TestRetryManagerGetNotFound verifies Get for non-existent message.
func TestRetryManagerGetNotFound(t *testing.T) {
	rm := NewRetryManager()
	_, ok := rm.Get([16]byte{99})
	if ok {
		t.Error("Get() should return false for non-existent message")
	}
}

// TestRetryManagerMultipleMessages verifies tracking multiple messages.
func TestRetryManagerMultipleMessages(t *testing.T) {
	rm := NewRetryManager()
	id1 := [16]byte{1}
	id2 := [16]byte{2}

	rm.Register(id1, RetryPolicy{MaxRetries: 1})
	rm.Register(id2, RetryPolicy{MaxRetries: 2})

	if rm.Count() != 2 {
		t.Errorf("Count() = %d, want 2", rm.Count())
	}

	rs1, _ := rm.Get(id1)
	rs2, _ := rm.Get(id2)

	if rs1 == rs2 {
		t.Error("separate messages should have separate retry states")
	}
}

// TestRetryStateNotFailedInitially verifies IsFailed is false initially.
func TestRetryStateNotFailedInitially(t *testing.T) {
	rs := NewRetryState(RetryPolicy{MaxRetries: 3})
	if rs.IsFailed() {
		t.Error("IsFailed() should be false initially")
	}
}

// TestRetryStatePartialResponseSentBlocksRetry verifies that once a partial
// response has been sent, ShouldRetry returns false even when retries remain.
// Retrying after partial response would corrupt the caller's stream.
func TestRetryStatePartialResponseSentBlocksRetry(t *testing.T) {
	rs := NewRetryState(RetryPolicy{
		MaxRetries: 10,
	})

	// Mark that a partial response has been written.
	rs.PartialResponseSent = true

	err := rs.ShouldRetry(FailureCrash)
	if !errors.Is(err, ErrPartialResponse) {
		t.Errorf("ShouldRetry() = %v, want ErrPartialResponse", err)
	}
	if !rs.IsFailed() {
		t.Error("IsFailed() should be true after partial response blocks retry")
	}
}

// TestRetryStatePartialResponseSentFalseAllowsRetry verifies that retries
// proceed normally when no partial response has been sent.
func TestRetryStatePartialResponseSentFalseAllowsRetry(t *testing.T) {
	rs := NewRetryState(RetryPolicy{
		MaxRetries: 3,
	})

	// PartialResponseSent defaults to false.
	if rs.PartialResponseSent {
		t.Fatal("PartialResponseSent should default to false")
	}

	err := rs.ShouldRetry(FailureCrash)
	if err != nil {
		t.Errorf("ShouldRetry() = %v, want nil (no partial response sent)", err)
	}
}

// TestRetryStateFailedAfterRuntimeExceeded verifies IsFailed after runtime exceeded.
func TestRetryStateFailedAfterRuntimeExceeded(t *testing.T) {
	rs := NewRetryState(RetryPolicy{MaxRetries: 3})
	_ = rs.ShouldRetry(FailureRuntimeExceeded)
	if !rs.IsFailed() {
		t.Error("IsFailed() should be true after RuntimeExceeded")
	}
}
