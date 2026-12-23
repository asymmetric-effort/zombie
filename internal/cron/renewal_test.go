package cron

import (
	"sync"
	"testing"
	"time"
)

// mockClaimRenewer implements ClaimRenewer for testing.
type mockClaimRenewer struct {
	mu        sync.Mutex
	renewed   map[[16]byte]int
	renewErr  error
	failHosts map[[16]byte]bool
}

func newMockClaimRenewer() *mockClaimRenewer {
	return &mockClaimRenewer{
		renewed:   make(map[[16]byte]int),
		failHosts: make(map[[16]byte]bool),
	}
}

func (m *mockClaimRenewer) RenewGrant(hostID [16]byte, _ ClaimKey, _ [16]byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.renewErr != nil {
		return m.renewErr
	}
	if m.failHosts[hostID] {
		return ErrRenewalFailed
	}
	m.renewed[hostID]++
	return nil
}

// TestRenewalManagerTrackUntrack verifies tracking and untracking claims.
func TestRenewalManagerTrackUntrack(t *testing.T) {
	store := NewClaimStore(30 * time.Second)
	renewer := newMockClaimRenewer()
	invoker := NewInvocationManager(makeID(10), newMockZombiedClient(), &mockInvocationRecorder{})

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 30*time.Second)

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}

	rm.TrackClaim(key)
	if !rm.IsTracked(key) {
		t.Error("claim should be tracked")
	}
	if rm.TrackedCount() != 1 {
		t.Errorf("tracked count = %d, want 1", rm.TrackedCount())
	}

	rm.UntrackClaim(key)
	if rm.IsTracked(key) {
		t.Error("claim should not be tracked after untrack")
	}
	if rm.TrackedCount() != 0 {
		t.Errorf("tracked count = %d, want 0", rm.TrackedCount())
	}
}

// TestRenewalManagerRenewClaim verifies successful claim renewal.
func TestRenewalManagerRenewClaim(t *testing.T) {
	store := NewClaimStore(30 * time.Second)
	renewer := newMockClaimRenewer()
	invoker := NewInvocationManager(makeID(10), newMockZombiedClient(), &mockInvocationRecorder{})

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 30*time.Second)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}
	rm.TrackClaim(key)

	hosts := [][16]byte{makeID(1), makeID(2), makeID(3)}
	count, err := rm.RenewClaim(key, hosts)
	if err != nil {
		t.Fatalf("RenewClaim error: %v", err)
	}
	if count != 3 {
		t.Errorf("renewed count = %d, want 3", count)
	}
}

// TestRenewalManagerRenewClaimPartialFailure verifies partial renewal.
func TestRenewalManagerRenewClaimPartialFailure(t *testing.T) {
	store := NewClaimStore(30 * time.Second)
	renewer := newMockClaimRenewer()
	renewer.failHosts[makeID(2)] = true
	invoker := NewInvocationManager(makeID(10), newMockZombiedClient(), &mockInvocationRecorder{})

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 30*time.Second)
	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: time.Now()}
	rm.TrackClaim(key)

	hosts := [][16]byte{makeID(1), makeID(2), makeID(3)}
	count, _ := rm.RenewClaim(key, hosts)
	if count != 2 {
		t.Errorf("renewed count = %d, want 2", count)
	}
}

// TestRenewalManagerCheckExpiry verifies that expired claims trigger stop.
func TestRenewalManagerCheckExpiry(t *testing.T) {
	now := time.Now()
	store := NewClaimStore(10 * time.Second)
	renewer := newMockClaimRenewer()
	zombied := newMockZombiedClient()
	recorder := &mockInvocationRecorder{}
	invoker := NewInvocationManager(makeID(10), zombied, recorder)

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 10*time.Second)
	rm.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}

	// Start an invocation so stop has something to stop.
	_ = invoker.StartInvocation(makeID(1), key, 0)

	rm.TrackClaim(key)

	// Advance past half the TTL without renewing.
	now = now.Add(6 * time.Second)

	stopped := rm.CheckExpiry()
	if len(stopped) != 1 {
		t.Errorf("stopped count = %d, want 1", len(stopped))
	}

	// Second check should not stop again.
	stopped2 := rm.CheckExpiry()
	if len(stopped2) != 0 {
		t.Errorf("second stopped count = %d, want 0", len(stopped2))
	}
}

// TestRenewalManagerCheckExpiryNoExpired verifies no stop when recently renewed.
func TestRenewalManagerCheckExpiryNoExpired(t *testing.T) {
	now := time.Now()
	store := NewClaimStore(30 * time.Second)
	renewer := newMockClaimRenewer()
	invoker := NewInvocationManager(makeID(10), newMockZombiedClient(), &mockInvocationRecorder{})

	rm := NewRenewalManager(makeID(10), store, renewer, invoker, 30*time.Second)
	rm.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	rm.TrackClaim(key)

	// Advance only 5 seconds (well within half TTL of 15s).
	now = now.Add(5 * time.Second)

	stopped := rm.CheckExpiry()
	if len(stopped) != 0 {
		t.Errorf("stopped count = %d, want 0", len(stopped))
	}
}

// TestRenewalInterval verifies the renewal interval calculation.
func TestRenewalInterval(t *testing.T) {
	ttl := 20 * time.Second
	interval := RenewalInterval(ttl)
	if interval != 5*time.Second {
		t.Errorf("interval = %v, want %v", interval, 5*time.Second)
	}
}
