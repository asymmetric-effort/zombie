package cron

import (
	"crypto/sha256"
	"encoding/binary"
	"sort"
	"time"
)

// HostScore represents a host and its deterministic ranking score for a
// particular (function ID, scheduled time) pair.
type HostScore struct {
	// HostID identifies the host.
	HostID [16]byte

	// Score is the deterministic hash score.
	Score [32]byte
}

// RankHosts returns the hosts ranked in deterministic order for the given
// function ID and scheduled time. The ranking is computed by hashing
// (function ID, scheduled time, host ID) for each host, then sorting by the
// hash. This produces the same order on every host.
func RankHosts(functionID [16]byte, scheduledTime time.Time, hostIDs [][16]byte) []HostScore {
	if len(hostIDs) == 0 {
		return nil
	}

	scores := make([]HostScore, len(hostIDs))
	for i, hostID := range hostIDs {
		scores[i] = HostScore{
			HostID: hostID,
			Score:  computeRankingHash(functionID, scheduledTime, hostID),
		}
	}

	sort.Slice(scores, func(i, j int) bool {
		return compareBytes(scores[i].Score[:], scores[j].Score[:]) < 0
	})

	return scores
}

// computeRankingHash computes SHA-256(functionID || scheduledTimeUnixNano || hostID).
// Using the scheduled time truncated to the minute ensures all hosts compute
// the same hash for the same scheduled invocation.
func computeRankingHash(functionID [16]byte, scheduledTime time.Time, hostID [16]byte) [32]byte {
	var buf [40]byte // 16 + 8 + 16
	copy(buf[0:16], functionID[:])
	binary.BigEndian.PutUint64(buf[16:24], uint64(scheduledTime.Truncate(time.Minute).UnixNano()))
	copy(buf[24:40], hostID[:])
	return sha256.Sum256(buf[:])
}

// compareBytes compares two byte slices lexicographically.
// Returns -1 if a < b, 0 if a == b, 1 if a > b.
func compareBytes(a, b []byte) int {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	for i := 0; i < minLen; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

// FirstHost returns the first host in the ranked order, or false if the list
// is empty.
func FirstHost(functionID [16]byte, scheduledTime time.Time, hostIDs [][16]byte) ([16]byte, bool) {
	ranked := RankHosts(functionID, scheduledTime, hostIDs)
	if len(ranked) == 0 {
		return [16]byte{}, false
	}
	return ranked[0].HostID, true
}

// HostRank returns the zero-based rank of the given host, or -1 if the host
// is not in the list.
func HostRank(functionID [16]byte, scheduledTime time.Time, hostIDs [][16]byte, hostID [16]byte) int {
	ranked := RankHosts(functionID, scheduledTime, hostIDs)
	for i, s := range ranked {
		if s.HostID == hostID {
			return i
		}
	}
	return -1
}
