package cron

import (
	"errors"
	"sync"
	"time"
)

// ClaimState represents the state of a claim in the state machine.
type ClaimState int

const (
	// ClaimStateIdle means no claim is in progress.
	ClaimStateIdle ClaimState = iota

	// ClaimStatePending means the host has requested the claim and is
	// waiting for quorum grants.
	ClaimStatePending

	// ClaimStateGranted means a quorum of hosts has granted the claim.
	ClaimStateGranted

	// ClaimStateStarted means the invocation has been recorded as started
	// on a quorum.
	ClaimStateStarted

	// ClaimStateComplete means the invocation completed successfully.
	ClaimStateComplete

	// ClaimStateFailed means the invocation failed.
	ClaimStateFailed

	// ClaimStateExpired means the claim grants expired without renewal.
	ClaimStateExpired
)

// Errors returned by claim operations.
var (
	// ErrClaimAlreadyGranted is returned when a claim is already granted
	// to another host.
	ErrClaimAlreadyGranted = errors.New("cron: claim already granted to another host")

	// ErrClaimAlreadyRecorded is returned when an invocation is already
	// recorded as started, complete or failed.
	ErrClaimAlreadyRecorded = errors.New("cron: invocation already recorded")

	// ErrNoQuorum is returned when a quorum cannot be reached.
	ErrNoQuorum = errors.New("cron: quorum not reached")

	// ErrClaimExpired is returned when a claim has expired.
	ErrClaimExpired = errors.New("cron: claim expired")

	// ErrNotClaimHolder is returned when a host tries to record an
	// invocation but does not hold the grant.
	ErrNotClaimHolder = errors.New("cron: not the claim holder")
)

// ClaimKey uniquely identifies a claim for a function at a scheduled time.
type ClaimKey struct {
	// FunctionID identifies the function.
	FunctionID [16]byte

	// ScheduledTime is the UTC minute the invocation was due.
	ScheduledTime time.Time
}

// Grant represents a single host's grant for a claim.
type Grant struct {
	// HostID is the host that granted the claim.
	HostID [16]byte

	// GrantedTo is the host that received the grant.
	GrantedTo [16]byte

	// GrantedAt is when the grant was issued.
	GrantedAt time.Time

	// ExpiresAt is when the grant expires if not renewed.
	ExpiresAt time.Time
}

// Claim represents the full state of a claim for a scheduled invocation.
type Claim struct {
	// Key identifies this claim.
	Key ClaimKey

	// State is the current state of the claim.
	State ClaimState

	// HolderID is the host that holds the claim (after quorum grant).
	HolderID [16]byte

	// Grants maps granting host ID to its grant.
	Grants map[[16]byte]*Grant

	// RequestedAt is when the claim was first requested.
	RequestedAt time.Time

	// RetryNumber is the current retry number (0 for original invocation).
	RetryNumber uint32
}

// ClaimStore manages claims across all scheduled invocations.
// It tracks grants and enforces the rule that no host grants a claim for an
// invocation already recorded as started, complete, or failed (except retries).
type ClaimStore struct {
	mu                  sync.Mutex
	claims              map[ClaimKey]*Claim
	claimTTL            time.Duration
	now                 func() time.Time
	tombstonedHostCount int
}

// NewClaimStore creates a claim store with the given claim TTL.
func NewClaimStore(claimTTL time.Duration) *ClaimStore {
	return &ClaimStore{
		claims:   make(map[ClaimKey]*Claim),
		claimTTL: claimTTL,
		now:      time.Now,
	}
}

// RequestClaim initiates a claim request from a host. Returns the claim
// or an error if the invocation is already recorded.
func (cs *ClaimStore) RequestClaim(key ClaimKey, requesterID [16]byte, retryNumber uint32) (*Claim, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	existing, ok := cs.claims[key]
	if ok {
		// If already recorded as started/complete/failed, deny unless it is a retry.
		if existing.State == ClaimStateStarted ||
			existing.State == ClaimStateComplete ||
			existing.State == ClaimStateFailed {
			if retryNumber <= existing.RetryNumber {
				return nil, ErrClaimAlreadyRecorded
			}
			// Allow retry with higher retry number: reset the claim.
		}

		// If already granted to another host and not expired, deny.
		if existing.State == ClaimStateGranted || existing.State == ClaimStatePending {
			if existing.HolderID != requesterID && existing.HolderID != [16]byte{} {
				// Check if the existing grants are expired.
				if !cs.allGrantsExpired(existing) {
					return nil, ErrClaimAlreadyGranted
				}
			}
		}
	}

	now := cs.now()
	claim := &Claim{
		Key:         key,
		State:       ClaimStatePending,
		HolderID:    requesterID,
		Grants:      make(map[[16]byte]*Grant),
		RequestedAt: now,
		RetryNumber: retryNumber,
	}
	cs.claims[key] = claim
	return claim, nil
}

// AddGrant adds a grant from a host for a claim. Returns an error if the
// invocation is already recorded or the claim is not pending.
func (cs *ClaimStore) AddGrant(key ClaimKey, granterID [16]byte, grantedTo [16]byte) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	claim, ok := cs.claims[key]
	if !ok {
		return ErrClaimAlreadyRecorded
	}

	// Do not grant if already recorded (except retries handled via RequestClaim).
	if claim.State == ClaimStateComplete || claim.State == ClaimStateFailed {
		return ErrClaimAlreadyRecorded
	}
	if claim.State == ClaimStateStarted {
		return ErrClaimAlreadyRecorded
	}

	// Only grant to the current holder.
	if claim.HolderID != grantedTo {
		return ErrClaimAlreadyGranted
	}

	now := cs.now()
	claim.Grants[granterID] = &Grant{
		HostID:    granterID,
		GrantedTo: grantedTo,
		GrantedAt: now,
		ExpiresAt: now.Add(cs.claimTTL),
	}
	return nil
}

// SetTombstonedHostCount sets the number of tombstoned hosts. Tombstoned
// hosts are included in the quorum calculation so that a cluster with
// recently removed hosts still requires a majority of the original size.
func (cs *ClaimStore) SetTombstonedHostCount(count int) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.tombstonedHostCount = count
}

// TombstonedHostCount returns the number of tombstoned hosts tracked by this
// store.
func (cs *ClaimStore) TombstonedHostCount() int {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.tombstonedHostCount
}

// CheckQuorum checks whether the claim has received grants from a quorum
// of hosts. The quorum size is ((availableHosts + tombstonedHosts)/2)+1,
// where tombstoned hosts are included so that the quorum threshold accounts
// for recently removed hosts.
func (cs *ClaimStore) CheckQuorum(key ClaimKey, availableHosts int) bool {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	claim, ok := cs.claims[key]
	if !ok {
		return false
	}

	totalHosts := availableHosts + cs.tombstonedHostCount
	quorumSize := totalHosts/2 + 1
	activeGrants := cs.countActiveGrants(claim)
	if activeGrants >= quorumSize {
		if claim.State == ClaimStatePending {
			claim.State = ClaimStateGranted
		}
		return true
	}
	return false
}

// GetClaim returns the claim for the given key, or nil.
func (cs *ClaimStore) GetClaim(key ClaimKey) *Claim {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	claim, ok := cs.claims[key]
	if !ok {
		return nil
	}
	return copyClaim(claim)
}

// SetState sets the state of a claim. Only the claim holder can transition
// the state.
func (cs *ClaimStore) SetState(key ClaimKey, holderID [16]byte, state ClaimState) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	claim, ok := cs.claims[key]
	if !ok {
		return ErrClaimExpired
	}
	if claim.HolderID != holderID {
		return ErrNotClaimHolder
	}
	claim.State = state
	return nil
}

// ReleaseClaim releases all grants for a claim, returning it to idle.
func (cs *ClaimStore) ReleaseClaim(key ClaimKey, holderID [16]byte) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	claim, ok := cs.claims[key]
	if !ok {
		return
	}
	if claim.HolderID != holderID {
		return
	}
	claim.State = ClaimStateIdle
	claim.Grants = make(map[[16]byte]*Grant)
	claim.HolderID = [16]byte{}
}

// IsRecorded reports whether an invocation has been recorded (started,
// complete or failed).
func (cs *ClaimStore) IsRecorded(key ClaimKey) bool {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	claim, ok := cs.claims[key]
	if !ok {
		return false
	}
	return claim.State == ClaimStateStarted ||
		claim.State == ClaimStateComplete ||
		claim.State == ClaimStateFailed
}

// AllClaims returns a snapshot of all claims.
func (cs *ClaimStore) AllClaims() []Claim {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	out := make([]Claim, 0, len(cs.claims))
	for _, c := range cs.claims {
		out = append(out, *copyClaim(c))
	}
	return out
}

// countActiveGrants returns the number of non-expired grants. Caller holds mu.
func (cs *ClaimStore) countActiveGrants(claim *Claim) int {
	now := cs.now()
	count := 0
	for _, g := range claim.Grants {
		if now.Before(g.ExpiresAt) {
			count++
		}
	}
	return count
}

// allGrantsExpired reports whether all grants have expired. Caller holds mu.
func (cs *ClaimStore) allGrantsExpired(claim *Claim) bool {
	if len(claim.Grants) == 0 {
		return true
	}
	now := cs.now()
	for _, g := range claim.Grants {
		if now.Before(g.ExpiresAt) {
			return false
		}
	}
	return true
}

// copyClaim makes a shallow copy of a claim with a copy of the grants map.
func copyClaim(c *Claim) *Claim {
	cp := *c
	cp.Grants = make(map[[16]byte]*Grant, len(c.Grants))
	for k, v := range c.Grants {
		grantCopy := *v
		cp.Grants[k] = &grantCopy
	}
	return &cp
}

// QuorumSize computes the quorum size for claims. This counts tombstoned
// hosts (different from regular quorum).
func QuorumSize(totalHostsIncludingTombstoned int) int {
	return totalHostsIncludingTombstoned/2 + 1
}
