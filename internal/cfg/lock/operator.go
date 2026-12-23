package lock

import (
	"sync"
	"time"
)

// ChangeType classifies configuration changes for operator lock exemptions.
type ChangeType int

const (
	// ChangeNormal is a regular configuration change.
	ChangeNormal ChangeType = iota

	// ChangeTombstone is a tombstone creation or clearing.
	ChangeTombstone

	// ChangeRestore is a host restore operation.
	ChangeRestore

	// ChangeMajorUpgrade is a MAJOR version upgrade under function lock.
	ChangeMajorUpgrade

	// ChangeTLSRenewal is a TLS certificate renewal.
	ChangeTLSRenewal

	// ChangeFunctionNamespace is a write to a function's own namespace.
	ChangeFunctionNamespace

	// ChangeSchedule is a schedule record (always exempt from all locks).
	ChangeSchedule
)

// OperatorLock is a manual lock set by an operator via zombie lock/unlock.
// When active, most configuration changes are blocked. Exemptions include
// tombstones, restores, MAJOR upgrades under function lock, TLS renewals,
// and function namespace writes.
type OperatorLock struct {
	mu       sync.Mutex
	locked   bool
	lockedBy []byte
	lockedAt time.Time
	now      func() time.Time
}

// NewOperatorLock creates an unlocked operator lock.
func NewOperatorLock() *OperatorLock {
	return &OperatorLock{
		now: time.Now,
	}
}

// Lock activates the operator lock with the given operator identifier.
func (o *OperatorLock) Lock(operator []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.locked = true
	o.lockedBy = make([]byte, len(operator))
	copy(o.lockedBy, operator)
	o.lockedAt = o.now()
}

// Unlock deactivates the operator lock.
func (o *OperatorLock) Unlock() {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.locked = false
	o.lockedBy = nil
}

// IsLocked reports whether the operator lock is active.
func (o *OperatorLock) IsLocked() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.locked
}

// IsExempt reports whether the given change type is exempt from the
// operator lock.
func (o *OperatorLock) IsExempt(ct ChangeType) bool {
	switch ct {
	case ChangeTombstone, ChangeRestore, ChangeMajorUpgrade,
		ChangeTLSRenewal, ChangeFunctionNamespace, ChangeSchedule:
		return true
	default:
		return false
	}
}

// Check returns ErrOperatorLocked if the lock is active and the change
// type is not exempt. Returns nil otherwise.
func (o *OperatorLock) Check(ct ChangeType) error {
	if o.IsExempt(ct) {
		return nil
	}
	if o.IsLocked() {
		return ErrOperatorLocked
	}
	return nil
}

// LockedBy returns the operator who set the lock, or nil if unlocked.
func (o *OperatorLock) LockedBy() []byte {
	o.mu.Lock()
	defer o.mu.Unlock()

	if !o.locked {
		return nil
	}
	cp := make([]byte, len(o.lockedBy))
	copy(cp, o.lockedBy)
	return cp
}
