package cron

import (
	"testing"
	"time"
)

// TestClaimStoreRequestAndGrant verifies the basic claim request and grant flow.
func TestClaimStoreRequestAndGrant(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	claim, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}
	if claim.State != ClaimStatePending {
		t.Errorf("state = %d, want %d", claim.State, ClaimStatePending)
	}

	// Add grants from 3 hosts.
	for i := byte(1); i <= 3; i++ {
		if err := cs.AddGrant(key, makeID(i), host); err != nil {
			t.Fatalf("AddGrant(%d) error: %v", i, err)
		}
	}

	// Check quorum with 5 total hosts (quorum = 3).
	if !cs.CheckQuorum(key, 5) {
		t.Error("expected quorum to be reached")
	}

	got := cs.GetClaim(key)
	if got.State != ClaimStateGranted {
		t.Errorf("state = %d, want %d", got.State, ClaimStateGranted)
	}
}

// TestClaimStoreNoQuorum verifies that insufficient grants do not form a quorum.
func TestClaimStoreNoQuorum(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	// Add only 2 grants.
	for i := byte(1); i <= 2; i++ {
		if err := cs.AddGrant(key, makeID(i), host); err != nil {
			t.Fatalf("AddGrant(%d) error: %v", i, err)
		}
	}

	// With 5 hosts, quorum = 3. Should not be reached.
	if cs.CheckQuorum(key, 5) {
		t.Error("quorum should not be reached with 2 grants out of 5")
	}
}

// TestClaimStoreAlreadyRecorded verifies that grants are denied for
// already-recorded invocations.
func TestClaimStoreAlreadyRecorded(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	// Mark as started.
	if err := cs.SetState(key, host, ClaimStateStarted); err != nil {
		t.Fatalf("SetState error: %v", err)
	}

	// Another host should not be able to request the claim.
	_, err = cs.RequestClaim(key, makeID(20), 0)
	if err != ErrClaimAlreadyRecorded {
		t.Errorf("expected ErrClaimAlreadyRecorded, got %v", err)
	}
}

// TestClaimStoreRetryAllowedAfterFailed verifies that a retry with a higher
// retry number is allowed after failure.
func TestClaimStoreRetryAllowedAfterFailed(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	// Mark as failed.
	if err := cs.SetState(key, host, ClaimStateFailed); err != nil {
		t.Fatalf("SetState error: %v", err)
	}

	// Retry with higher retry number should work.
	claim, err := cs.RequestClaim(key, makeID(20), 1)
	if err != nil {
		t.Fatalf("retry RequestClaim error: %v", err)
	}
	if claim.RetryNumber != 1 {
		t.Errorf("retry number = %d, want 1", claim.RetryNumber)
	}
}

// TestClaimStoreRetryDeniedSameNumber verifies that a retry with the same
// retry number is denied.
func TestClaimStoreRetryDeniedSameNumber(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	if err := cs.SetState(key, host, ClaimStateFailed); err != nil {
		t.Fatalf("SetState error: %v", err)
	}

	// Retry with same number (0) should be denied.
	_, err = cs.RequestClaim(key, makeID(20), 0)
	if err != ErrClaimAlreadyRecorded {
		t.Errorf("expected ErrClaimAlreadyRecorded, got %v", err)
	}
}

// TestClaimStoreGrantExpiry verifies that expired grants do not count
// toward the quorum.
func TestClaimStoreGrantExpiry(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(10 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	// Add 3 grants.
	for i := byte(1); i <= 3; i++ {
		if err := cs.AddGrant(key, makeID(i), host); err != nil {
			t.Fatalf("AddGrant error: %v", err)
		}
	}

	// Advance past TTL.
	now = now.Add(11 * time.Second)

	// Quorum should not be reached because grants expired.
	if cs.CheckQuorum(key, 5) {
		t.Error("quorum should not be reached with expired grants")
	}
}

// TestClaimStoreRelease verifies releasing a claim.
func TestClaimStoreRelease(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	cs.ReleaseClaim(key, host)

	got := cs.GetClaim(key)
	if got.State != ClaimStateIdle {
		t.Errorf("state after release = %d, want %d", got.State, ClaimStateIdle)
	}
}

// TestClaimStoreReleaseWrongHolder verifies that only the holder can release.
func TestClaimStoreReleaseWrongHolder(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	// Try to release from a different host.
	cs.ReleaseClaim(key, makeID(20))

	got := cs.GetClaim(key)
	if got.State != ClaimStatePending {
		t.Errorf("state = %d, want %d (should not have released)", got.State, ClaimStatePending)
	}
}

// TestClaimStoreSetStateNotHolder verifies that non-holders cannot set state.
func TestClaimStoreSetStateNotHolder(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	err = cs.SetState(key, makeID(20), ClaimStateStarted)
	if err != ErrNotClaimHolder {
		t.Errorf("expected ErrNotClaimHolder, got %v", err)
	}
}

// TestClaimStoreIsRecorded verifies the IsRecorded method.
func TestClaimStoreIsRecorded(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	if cs.IsRecorded(key) {
		t.Error("should not be recorded before request")
	}

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	if cs.IsRecorded(key) {
		t.Error("should not be recorded in pending state")
	}

	_ = cs.SetState(key, host, ClaimStateStarted)
	if !cs.IsRecorded(key) {
		t.Error("should be recorded in started state")
	}

	_ = cs.SetState(key, host, ClaimStateComplete)
	if !cs.IsRecorded(key) {
		t.Error("should be recorded in complete state")
	}
}

// TestClaimStoreAllClaims verifies AllClaims returns all claims.
func TestClaimStoreAllClaims(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	for i := byte(1); i <= 3; i++ {
		key := ClaimKey{FunctionID: makeID(i), ScheduledTime: now}
		_, err := cs.RequestClaim(key, makeID(10), 0)
		if err != nil {
			t.Fatalf("RequestClaim error: %v", err)
		}
	}

	all := cs.AllClaims()
	if len(all) != 3 {
		t.Errorf("AllClaims count = %d, want 3", len(all))
	}
}

// TestClaimStoreAddGrantWrongHolder verifies grants are denied to wrong holder.
func TestClaimStoreAddGrantWrongHolder(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	// Try to grant to wrong host.
	err = cs.AddGrant(key, makeID(1), makeID(20))
	if err != ErrClaimAlreadyGranted {
		t.Errorf("expected ErrClaimAlreadyGranted, got %v", err)
	}
}

// TestQuorumSize verifies the quorum size calculation.
func TestQuorumSize(t *testing.T) {
	cases := []struct {
		total int
		want  int
	}{
		{1, 1},
		{2, 2},
		{3, 2},
		{4, 3},
		{5, 3},
		{6, 4},
		{7, 4},
	}
	for _, c := range cases {
		got := QuorumSize(c.total)
		if got != c.want {
			t.Errorf("QuorumSize(%d) = %d, want %d", c.total, got, c.want)
		}
	}
}

// TestClaimStoreGetClaimMissing verifies GetClaim for missing key.
func TestClaimStoreGetClaimMissing(t *testing.T) {
	cs := NewClaimStore(30 * time.Second)
	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	if cs.GetClaim(key) != nil {
		t.Error("expected nil for missing claim")
	}
}

// TestClaimStoreCheckQuorumMissing verifies CheckQuorum for missing key.
func TestClaimStoreCheckQuorumMissing(t *testing.T) {
	cs := NewClaimStore(30 * time.Second)
	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	if cs.CheckQuorum(key, 3) {
		t.Error("expected false for missing claim")
	}
}

// TestClaimStoreSetStateMissing verifies SetState for missing key.
func TestClaimStoreSetStateMissing(t *testing.T) {
	cs := NewClaimStore(30 * time.Second)
	key := ClaimKey{FunctionID: makeID(99), ScheduledTime: time.Now()}
	err := cs.SetState(key, makeID(1), ClaimStateStarted)
	if err != ErrClaimExpired {
		t.Errorf("expected ErrClaimExpired, got %v", err)
	}
}

// TestClaimStoreAddGrantAfterComplete verifies grants are denied after completion.
func TestClaimStoreAddGrantAfterComplete(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, _ = cs.RequestClaim(key, host, 0)
	_ = cs.SetState(key, host, ClaimStateComplete)

	err := cs.AddGrant(key, makeID(1), host)
	if err != ErrClaimAlreadyRecorded {
		t.Errorf("expected ErrClaimAlreadyRecorded, got %v", err)
	}
}

// TestClaimStoreQuorumIncludesTombstonedHosts verifies that tombstoned hosts
// increase the quorum threshold. With 3 available hosts and 0 tombstoned, the
// quorum is 2. With 3 available and 2 tombstoned, the total is 5 and quorum
// is 3, so 2 grants are no longer sufficient.
func TestClaimStoreQuorumIncludesTombstonedHosts(t *testing.T) {
	now := time.Now()
	cs := NewClaimStore(30 * time.Second)
	cs.now = func() time.Time { return now }

	key := ClaimKey{FunctionID: makeID(1), ScheduledTime: now}
	host := makeID(10)

	_, err := cs.RequestClaim(key, host, 0)
	if err != nil {
		t.Fatalf("RequestClaim error: %v", err)
	}

	// Add 2 grants.
	for i := byte(1); i <= 2; i++ {
		if err := cs.AddGrant(key, makeID(i), host); err != nil {
			t.Fatalf("AddGrant(%d) error: %v", i, err)
		}
	}

	// With 3 available hosts and 0 tombstoned: quorum = (3+0)/2+1 = 2. Should pass.
	cs.SetTombstonedHostCount(0)
	if !cs.CheckQuorum(key, 3) {
		t.Error("expected quorum with 3 available, 0 tombstoned, 2 grants")
	}

	// Reset state back to pending for re-check.
	cs.mu.Lock()
	cs.claims[key].State = ClaimStatePending
	cs.mu.Unlock()

	// With 3 available hosts and 2 tombstoned: quorum = (3+2)/2+1 = 3. 2 grants insufficient.
	cs.SetTombstonedHostCount(2)
	if cs.CheckQuorum(key, 3) {
		t.Error("quorum should NOT be reached with 3 available, 2 tombstoned, only 2 grants")
	}

	// Verify the tombstoned count accessor.
	if cs.TombstonedHostCount() != 2 {
		t.Errorf("TombstonedHostCount() = %d, want 2", cs.TombstonedHostCount())
	}
}
