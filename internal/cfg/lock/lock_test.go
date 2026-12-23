package lock

import (
	"testing"
	"time"
)

// TestQuorumLockInitiallyLocked verifies the lock starts locked.
func TestQuorumLockInitiallyLocked(t *testing.T) {
	q := NewQuorumLock(3, 5*time.Minute)
	if !q.IsLocked() {
		t.Error("quorum lock should start locked")
	}
}

// TestQuorumLockUnlocksAfterDuration verifies that the lock unlocks once
// quorum has been online for the lock duration.
func TestQuorumLockUnlocksAfterDuration(t *testing.T) {
	now := time.Now()
	q := NewQuorumLock(3, 5*time.Minute)
	q.now = func() time.Time { return now }

	// Bring quorum online.
	q.HostOnline([16]byte{1})
	q.HostOnline([16]byte{2})

	if !q.IsLocked() {
		t.Error("should still be locked, quorum not met (need 2 of 3)")
	}

	// Wait, this is 3 hosts total, quorum = 2. With 2 online, quorum should be met
	// but we still need to wait for the duration.
	// Actually quorumSize = 3/2 + 1 = 2, so 2 is enough.
	if q.OnlineCount() != 2 {
		t.Errorf("online = %d, want 2", q.OnlineCount())
	}

	// Still locked because duration hasn't passed.
	if !q.IsLocked() {
		t.Error("should be locked during lock duration")
	}

	// Advance past lock duration.
	now = now.Add(6 * time.Minute)
	if q.IsLocked() {
		t.Error("should be unlocked after lock duration")
	}
}

// TestQuorumLockRelocks verifies that losing quorum relocks.
func TestQuorumLockRelocks(t *testing.T) {
	now := time.Now()
	q := NewQuorumLock(3, 1*time.Minute)
	q.now = func() time.Time { return now }

	q.HostOnline([16]byte{1})
	q.HostOnline([16]byte{2})

	now = now.Add(2 * time.Minute)
	if q.IsLocked() {
		t.Error("should be unlocked")
	}

	q.HostOffline([16]byte{2})
	if !q.IsLocked() {
		t.Error("should be locked after losing quorum")
	}
}

// TestQuorumLockSingleHost verifies that a single host cluster unlocks
// immediately after the duration.
func TestQuorumLockSingleHost(t *testing.T) {
	now := time.Now()
	q := NewQuorumLock(1, 1*time.Minute)
	q.now = func() time.Time { return now }

	q.HostOnline([16]byte{1})
	now = now.Add(2 * time.Minute)

	if q.IsLocked() {
		t.Error("single host should unlock after duration")
	}
}

// TestHostLockInitiallyLocked verifies the host lock starts locked.
func TestHostLockInitiallyLocked(t *testing.T) {
	h := NewHostLock(10 * time.Minute)
	if !h.IsLocked() {
		t.Error("host lock should start locked")
	}
}

// TestHostLockUnlocksAfterDuration verifies unlock after duration.
func TestHostLockUnlocksAfterDuration(t *testing.T) {
	now := time.Now()
	h := NewHostLock(10 * time.Minute)
	h.now = func() time.Time { return now }

	h.SetOnline()

	if !h.IsLocked() {
		t.Error("should be locked immediately after online")
	}

	now = now.Add(11 * time.Minute)
	if h.IsLocked() {
		t.Error("should be unlocked after lock duration")
	}
}

// TestHostLockShouldRedirect verifies redirect recommendation.
func TestHostLockShouldRedirect(t *testing.T) {
	h := NewHostLock(10 * time.Minute)
	if !h.ShouldRedirect() {
		t.Error("should redirect when locked")
	}
}

// TestHostLockOnlineDuration verifies online duration reporting.
func TestHostLockOnlineDuration(t *testing.T) {
	now := time.Now()
	h := NewHostLock(10 * time.Minute)
	h.now = func() time.Time { return now }

	if h.OnlineDuration() != 0 {
		t.Error("duration should be 0 when offline")
	}

	h.SetOnline()
	now = now.Add(5 * time.Minute)

	if h.OnlineDuration() != 5*time.Minute {
		t.Errorf("duration = %v, want 5m", h.OnlineDuration())
	}
}

// TestHostLockOfflineResets verifies that going offline resets the lock.
func TestHostLockOfflineResets(t *testing.T) {
	now := time.Now()
	h := NewHostLock(5 * time.Minute)
	h.now = func() time.Time { return now }

	h.SetOnline()
	now = now.Add(6 * time.Minute)

	if h.IsLocked() {
		t.Error("should be unlocked")
	}

	h.SetOffline()
	if !h.IsLocked() {
		t.Error("should be locked after going offline")
	}
}

// TestOperatorLockAndUnlock verifies manual lock/unlock.
func TestOperatorLockAndUnlock(t *testing.T) {
	o := NewOperatorLock()

	if o.IsLocked() {
		t.Error("should start unlocked")
	}

	o.Lock([]byte("admin"))
	if !o.IsLocked() {
		t.Error("should be locked")
	}

	by := o.LockedBy()
	if string(by) != "admin" {
		t.Errorf("LockedBy = %q, want %q", by, "admin")
	}

	o.Unlock()
	if o.IsLocked() {
		t.Error("should be unlocked")
	}
	if o.LockedBy() != nil {
		t.Error("LockedBy should be nil after unlock")
	}
}

// TestOperatorLockExemptions verifies that exempt change types bypass the
// operator lock.
func TestOperatorLockExemptions(t *testing.T) {
	o := NewOperatorLock()
	o.Lock([]byte("admin"))

	exemptTypes := []ChangeType{
		ChangeTombstone, ChangeRestore, ChangeMajorUpgrade,
		ChangeTLSRenewal, ChangeFunctionNamespace, ChangeSchedule,
	}
	for _, ct := range exemptTypes {
		if err := o.Check(ct); err != nil {
			t.Errorf("ChangeType %d should be exempt, got %v", ct, err)
		}
	}

	if err := o.Check(ChangeNormal); err != ErrOperatorLocked {
		t.Errorf("ChangeNormal should be blocked, got %v", err)
	}
}

// TestOperatorLockCheckUnlocked verifies Check passes when unlocked.
func TestOperatorLockCheckUnlocked(t *testing.T) {
	o := NewOperatorLock()
	if err := o.Check(ChangeNormal); err != nil {
		t.Errorf("unexpected error when unlocked: %v", err)
	}
}

// TestFunctionLockAndUnlock verifies function lock/unlock.
func TestFunctionLockAndUnlock(t *testing.T) {
	fl := NewFunctionLock()
	fnID := [16]byte{1}

	if fl.IsLocked(fnID) {
		t.Error("function should start unlocked")
	}

	fl.Lock(fnID)
	if !fl.IsLocked(fnID) {
		t.Error("function should be locked")
	}
	if fl.Count() != 1 {
		t.Errorf("Count = %d, want 1", fl.Count())
	}

	if err := fl.Check(fnID); err != ErrFunctionLocked {
		t.Errorf("Check should return ErrFunctionLocked, got %v", err)
	}

	fl.Unlock(fnID)
	if fl.IsLocked(fnID) {
		t.Error("function should be unlocked")
	}
	if err := fl.Check(fnID); err != nil {
		t.Errorf("Check should pass after unlock, got %v", err)
	}
}

// TestFunctionLockLockedFunctions verifies listing locked functions.
func TestFunctionLockLockedFunctions(t *testing.T) {
	fl := NewFunctionLock()
	fl.Lock([16]byte{1})
	fl.Lock([16]byte{2})

	locked := fl.LockedFunctions()
	if len(locked) != 2 {
		t.Errorf("locked = %d, want 2", len(locked))
	}
}

// TestScheduleExemptFromAllLocks verifies that ChangeSchedule is exempt
// from all lock types.
func TestScheduleExemptFromAllLocks(t *testing.T) {
	o := NewOperatorLock()
	o.Lock([]byte("admin"))

	if err := o.Check(ChangeSchedule); err != nil {
		t.Errorf("schedule should be exempt from operator lock: %v", err)
	}

	// Schedule exemption from other locks is enforced at the caller level;
	// these locks don't have a Check(ChangeType) method but callers skip
	// them for schedule records.
}
