package cron

import (
	"testing"
	"time"
)

// TestRetryTrackerRegisterAndNextRetry verifies basic retry registration
// and counting.
func TestRetryTrackerRegisterAndNextRetry(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	rt.Register(key, RetryPolicy{
		Enabled:    true,
		MaxRetries: 3,
		Interval:   5 * time.Second,
	})

	for i := uint32(1); i <= 3; i++ {
		retry, err := rt.NextRetry(key)
		if err != nil {
			t.Fatalf("NextRetry(%d) error: %v", i, err)
		}
		if retry != i {
			t.Errorf("retry number = %d, want %d", retry, i)
		}
	}

	// Fourth retry should fail.
	_, err := rt.NextRetry(key)
	if err != ErrRetriesExhausted {
		t.Errorf("expected ErrRetriesExhausted, got %v", err)
	}
}

// TestRetryTrackerDisabled verifies that disabled retries are rejected.
func TestRetryTrackerDisabled(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	rt.Register(key, RetryPolicy{
		Enabled: false,
	})

	_, err := rt.NextRetry(key)
	if err != ErrRetriesDisabled {
		t.Errorf("expected ErrRetriesDisabled, got %v", err)
	}
}

// TestRetryTrackerNotRegistered verifies unregistered keys.
func TestRetryTrackerNotRegistered(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	_, err := rt.NextRetry(key)
	if err != ErrRetriesDisabled {
		t.Errorf("expected ErrRetriesDisabled, got %v", err)
	}
}

// TestRetryTrackerReadyForRetry verifies interval-based readiness.
func TestRetryTrackerReadyForRetry(t *testing.T) {
	now := time.Now()
	rt := NewRetryTracker()
	rt.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	rt.Register(key, RetryPolicy{
		Enabled:    true,
		MaxRetries: 3,
		Interval:   10 * time.Second,
	})

	// Before first retry, should be ready.
	if !rt.ReadyForRetry(key) {
		t.Error("should be ready before first retry")
	}

	// Execute first retry.
	_, _ = rt.NextRetry(key)

	// Immediately after retry, should not be ready.
	now = now.Add(1 * time.Second)
	if rt.ReadyForRetry(key) {
		t.Error("should not be ready 1s after retry")
	}

	// After interval, should be ready.
	now = now.Add(10 * time.Second)
	if !rt.ReadyForRetry(key) {
		t.Error("should be ready after interval")
	}
}

// TestRetryTrackerMarkExhausted verifies manual exhaustion.
func TestRetryTrackerMarkExhausted(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	rt.Register(key, RetryPolicy{
		Enabled:    true,
		MaxRetries: 5,
	})

	if rt.IsExhausted(key) {
		t.Error("should not be exhausted initially")
	}

	rt.MarkExhausted(key)

	if !rt.IsExhausted(key) {
		t.Error("should be exhausted after mark")
	}

	_, err := rt.NextRetry(key)
	if err != ErrRetriesExhausted {
		t.Errorf("expected ErrRetriesExhausted, got %v", err)
	}
}

// TestRetryTrackerCurrentRetry verifies the current retry number.
func TestRetryTrackerCurrentRetry(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	if rt.CurrentRetry(key) != 0 {
		t.Error("current retry should be 0 for unregistered key")
	}

	rt.Register(key, RetryPolicy{Enabled: true, MaxRetries: 3})

	if rt.CurrentRetry(key) != 0 {
		t.Error("current retry should be 0 before first retry")
	}

	_, _ = rt.NextRetry(key)
	if rt.CurrentRetry(key) != 1 {
		t.Errorf("current retry = %d, want 1", rt.CurrentRetry(key))
	}
}

// TestRetryTrackerUnregister verifies removing from tracking.
func TestRetryTrackerUnregister(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	rt.Register(key, RetryPolicy{Enabled: true, MaxRetries: 3})
	if rt.TrackedCount() != 1 {
		t.Errorf("tracked count = %d, want 1", rt.TrackedCount())
	}

	rt.Unregister(key)
	if rt.TrackedCount() != 0 {
		t.Errorf("tracked count = %d, want 0", rt.TrackedCount())
	}
}

// TestShouldRetry verifies the ShouldRetry helper.
func TestShouldRetry(t *testing.T) {
	if ShouldRetry(RetryPolicy{Enabled: false}, 0) {
		t.Error("should not retry when disabled")
	}

	if !ShouldRetry(RetryPolicy{Enabled: true, MaxRetries: 3}, 0) {
		t.Error("should retry at 0/3")
	}

	if !ShouldRetry(RetryPolicy{Enabled: true, MaxRetries: 3}, 2) {
		t.Error("should retry at 2/3")
	}

	if ShouldRetry(RetryPolicy{Enabled: true, MaxRetries: 3}, 3) {
		t.Error("should not retry at 3/3")
	}
}

// TestRetryTrackerReadyForRetryDisabled verifies readiness with disabled retries.
func TestRetryTrackerReadyForRetryDisabled(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	rt.Register(key, RetryPolicy{Enabled: false})

	if rt.ReadyForRetry(key) {
		t.Error("should not be ready when disabled")
	}
}

// TestRetryTrackerReadyForRetryExhausted verifies readiness when exhausted.
func TestRetryTrackerReadyForRetryExhausted(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	rt.Register(key, RetryPolicy{Enabled: true, MaxRetries: 1, Interval: time.Second})
	_, _ = rt.NextRetry(key) // use the one retry
	_, _ = rt.NextRetry(key) // should mark exhausted

	if rt.ReadyForRetry(key) {
		t.Error("should not be ready when exhausted")
	}
}

// TestRetryTrackerMarkExhaustedNotRegistered verifies marking exhausted
// on an unregistered key is a no-op.
func TestRetryTrackerMarkExhaustedNotRegistered(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}

	// Should not panic.
	rt.MarkExhausted(key)

	if rt.IsExhausted(key) {
		t.Error("should not be exhausted for unregistered key")
	}
}

// TestRetryTrackerReadyForRetryNotRegistered verifies readiness for
// an unregistered key.
func TestRetryTrackerReadyForRetryNotRegistered(t *testing.T) {
	rt := NewRetryTracker()
	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}

	if rt.ReadyForRetry(key) {
		t.Error("should not be ready for unregistered key")
	}
}
