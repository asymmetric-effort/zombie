package cron

import (
	"errors"
	"sync"
	"time"
)

// ClaimRenewer abstracts the inter-host gRPC call to renew grants.
type ClaimRenewer interface {
	// RenewGrant asks a host to renew its grant for a claim.
	// Returns an error if the host refuses or is unreachable.
	RenewGrant(hostID [16]byte, key ClaimKey, holderID [16]byte) error
}

// Errors returned by renewal operations.
var (
	// ErrRenewalFailed is returned when a claim cannot be renewed
	// on enough hosts to maintain a quorum.
	ErrRenewalFailed = errors.New("cron: claim renewal failed")
)

// RenewalManager manages the renewal of claims while functions run.
// It periodically renews grants and stops functions before grants expire
// if renewal fails.
type RenewalManager struct {
	mu       sync.Mutex
	hostID   [16]byte
	store    *ClaimStore
	renewer  ClaimRenewer
	invoker  *InvocationManager
	claimTTL time.Duration
	renewals map[ClaimKey]*renewalState
	now      func() time.Time
}

// renewalState tracks renewal state for a single claim.
type renewalState struct {
	key           ClaimKey
	lastRenewed   time.Time
	renewalCount  uint64
	failedRenewAt time.Time
	stopped       bool
}

// NewRenewalManager creates a renewal manager.
func NewRenewalManager(
	hostID [16]byte,
	store *ClaimStore,
	renewer ClaimRenewer,
	invoker *InvocationManager,
	claimTTL time.Duration,
) *RenewalManager {
	return &RenewalManager{
		hostID:   hostID,
		store:    store,
		renewer:  renewer,
		invoker:  invoker,
		claimTTL: claimTTL,
		renewals: make(map[ClaimKey]*renewalState),
		now:      time.Now,
	}
}

// TrackClaim starts tracking a claim for renewal.
func (rm *RenewalManager) TrackClaim(key ClaimKey) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	rm.renewals[key] = &renewalState{
		key:         key,
		lastRenewed: rm.now(),
	}
}

// UntrackClaim stops tracking a claim for renewal.
func (rm *RenewalManager) UntrackClaim(key ClaimKey) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	delete(rm.renewals, key)
}

// RenewClaim renews the grants for a claim on the given hosts.
// Returns the number of successful renewals.
func (rm *RenewalManager) RenewClaim(key ClaimKey, grantingHosts [][16]byte) (int, error) {
	successCount := 0
	for _, hostID := range grantingHosts {
		err := rm.renewer.RenewGrant(hostID, key, rm.hostID)
		if err == nil {
			successCount++
		}
	}

	rm.mu.Lock()
	rs, ok := rm.renewals[key]
	if ok {
		if successCount > 0 {
			rs.lastRenewed = rm.now()
			rs.renewalCount++
		} else {
			rs.failedRenewAt = rm.now()
		}
	}
	rm.mu.Unlock()

	return successCount, nil
}

// RenewAll attempts to renew all tracked claims. For each claim, it renews
// the grants on the hosts that granted them. Returns the number of claims
// that were successfully renewed with a quorum.
func (rm *RenewalManager) RenewAll(totalHosts int) int {
	rm.mu.Lock()
	keys := make([]ClaimKey, 0, len(rm.renewals))
	for k := range rm.renewals {
		keys = append(keys, k)
	}
	rm.mu.Unlock()

	quorumSize := QuorumSize(totalHosts)
	renewed := 0
	for _, key := range keys {
		claim := rm.store.GetClaim(key)
		if claim == nil {
			continue
		}

		grantingHosts := make([][16]byte, 0, len(claim.Grants))
		for hostID := range claim.Grants {
			grantingHosts = append(grantingHosts, hostID)
		}

		count, _ := rm.RenewClaim(key, grantingHosts)
		if count >= quorumSize {
			renewed++
		}
	}
	return renewed
}

// CheckExpiry checks all tracked claims for expired grants. For claims where
// grants are about to expire and cannot be renewed, it stops the function
// before the grants expire. Returns the keys of claims that were stopped.
func (rm *RenewalManager) CheckExpiry() []ClaimKey {
	rm.mu.Lock()
	var toStop []ClaimKey
	now := rm.now()
	for key, rs := range rm.renewals {
		if rs.stopped {
			continue
		}
		// Stop the function if we haven't renewed within half the TTL.
		deadline := rs.lastRenewed.Add(rm.claimTTL / 2)
		if now.After(deadline) {
			toStop = append(toStop, key)
			rs.stopped = true
		}
	}
	rm.mu.Unlock()

	var stopped []ClaimKey
	for _, key := range toStop {
		err := rm.invoker.StopInvocation(key)
		if err == nil {
			stopped = append(stopped, key)
		}
	}
	return stopped
}

// IsTracked reports whether a claim is being tracked for renewal.
func (rm *RenewalManager) IsTracked(key ClaimKey) bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	_, ok := rm.renewals[key]
	return ok
}

// TrackedCount returns the number of claims being tracked.
func (rm *RenewalManager) TrackedCount() int {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return len(rm.renewals)
}

// RenewalInterval returns the recommended interval between renewal attempts.
// It is one quarter of the claim TTL, so a grant is renewed at least twice
// before it expires.
func RenewalInterval(claimTTL time.Duration) time.Duration {
	return claimTTL / 4
}
