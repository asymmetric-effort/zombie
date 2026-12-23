// Package partition implements network partition detection and recovery for
// zombie-cfg. When a partition occurs, the side with fewer hosts backs off.
// If both sides are equal, a random tiebreaker decides. During a long
// partition each side tombstones the other. On heal, configurations are
// merged using the same conflict rules as branch merging.
package partition

import (
	"crypto/rand"
	"encoding/binary"
	"sync"
	"time"
)

// Side represents one side of a network partition.
type Side struct {
	// HostIDs are the hosts on this side.
	HostIDs [][16]byte

	// Tiebreaker is a random number for equal-size partition resolution.
	Tiebreaker uint64
}

// Partition represents a detected network partition.
type Partition struct {
	// Local is the local side of the partition.
	Local Side

	// Remote is the remote side of the partition.
	Remote Side

	// DetectedAt is when the partition was first detected.
	DetectedAt time.Time

	// Healed indicates whether the partition has been resolved.
	Healed bool

	// HealedAt is when the partition was resolved.
	HealedAt time.Time
}

// Recovery manages partition detection and recovery.
type Recovery struct {
	mu               sync.Mutex
	partitions       []Partition
	longPartitionTTL time.Duration
	now              func() time.Time
}

// NewRecovery creates a partition recovery manager. The longPartitionTTL is
// the duration after which each side tombstones the other.
func NewRecovery(longPartitionTTL time.Duration) *Recovery {
	return &Recovery{
		longPartitionTTL: longPartitionTTL,
		now:              time.Now,
	}
}

// DetectPartition records a partition between local and remote hosts.
// Returns true if a new partition was recorded (not a duplicate).
func (r *Recovery) DetectPartition(localHosts, remoteHosts [][16]byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check if this partition is already tracked.
	for _, p := range r.partitions {
		if !p.Healed && hostsMatch(p.Remote.HostIDs, remoteHosts) {
			return false
		}
	}

	r.partitions = append(r.partitions, Partition{
		Local: Side{
			HostIDs:    copyHosts(localHosts),
			Tiebreaker: randomUint64(),
		},
		Remote: Side{
			HostIDs:    copyHosts(remoteHosts),
			Tiebreaker: randomUint64(),
		},
		DetectedAt: r.now(),
	})
	return true
}

// ShouldBackOff reports whether the local side should back off (stop
// accepting writes) for the partition involving the given remote hosts.
// The side with fewer hosts backs off. If equal, the side with the lower
// tiebreaker backs off.
func (r *Recovery) ShouldBackOff(remoteHosts [][16]byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, p := range r.partitions {
		if !p.Healed && hostsMatch(p.Remote.HostIDs, remoteHosts) {
			localCount := len(p.Local.HostIDs)
			remoteCount := len(p.Remote.HostIDs)

			if localCount < remoteCount {
				return true
			}
			if localCount == remoteCount {
				return p.Local.Tiebreaker < p.Remote.Tiebreaker
			}
			return false
		}
	}
	return false
}

// IsLongPartition reports whether the partition with the given remote hosts
// has lasted longer than the long partition TTL.
func (r *Recovery) IsLongPartition(remoteHosts [][16]byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, p := range r.partitions {
		if !p.Healed && hostsMatch(p.Remote.HostIDs, remoteHosts) {
			return r.now().Sub(p.DetectedAt) >= r.longPartitionTTL
		}
	}
	return false
}

// HealPartition marks a partition as healed. Returns false if no matching
// active partition is found.
func (r *Recovery) HealPartition(remoteHosts [][16]byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.partitions {
		if !r.partitions[i].Healed && hostsMatch(r.partitions[i].Remote.HostIDs, remoteHosts) {
			r.partitions[i].Healed = true
			r.partitions[i].HealedAt = r.now()
			return true
		}
	}
	return false
}

// ActivePartitions returns all unhealed partitions.
func (r *Recovery) ActivePartitions() []Partition {
	r.mu.Lock()
	defer r.mu.Unlock()

	var out []Partition
	for _, p := range r.partitions {
		if !p.Healed {
			cp := p
			cp.Local.HostIDs = copyHosts(p.Local.HostIDs)
			cp.Remote.HostIDs = copyHosts(p.Remote.HostIDs)
			out = append(out, cp)
		}
	}
	return out
}

// hostsMatch checks if two host ID slices contain the same hosts (order
// insensitive).
func hostsMatch(a, b [][16]byte) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[[16]byte]bool, len(a))
	for _, h := range a {
		set[h] = true
	}
	for _, h := range b {
		if !set[h] {
			return false
		}
	}
	return true
}

// copyHosts returns a deep copy of a host ID slice.
func copyHosts(hosts [][16]byte) [][16]byte {
	cp := make([][16]byte, len(hosts))
	copy(cp, hosts)
	return cp
}

// randomUint64 returns a cryptographically random uint64.
func randomUint64() uint64 {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return binary.BigEndian.Uint64(buf[:])
}
