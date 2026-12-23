package health

import (
	"encoding/json"
	"net/http"
	"sync"
)

// ClusterStats holds cluster-level statistics for zombie-cfg.
type ClusterStats struct {
	mu              sync.Mutex
	tombstoneCount  int
	namespaceCount  int
	peerCount       int
	quorumLocked    bool
	hostLocked      bool
	operatorLocked  bool
	functionLocked  int
	historyRecords  int
	scheduleRecords int
}

// NewClusterStats creates a new cluster stats tracker.
func NewClusterStats() *ClusterStats {
	return &ClusterStats{}
}

// Update sets all stats atomically.
func (cs *ClusterStats) Update(
	tombstones, namespaces, peers int,
	quorumLocked, hostLocked, operatorLocked bool,
	functionLocked, historyRecords, scheduleRecords int,
) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	cs.tombstoneCount = tombstones
	cs.namespaceCount = namespaces
	cs.peerCount = peers
	cs.quorumLocked = quorumLocked
	cs.hostLocked = hostLocked
	cs.operatorLocked = operatorLocked
	cs.functionLocked = functionLocked
	cs.historyRecords = historyRecords
	cs.scheduleRecords = scheduleRecords
}

// Snapshot returns the current stats as a serialisable map.
func (cs *ClusterStats) Snapshot() map[string]interface{} {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	return map[string]interface{}{
		"tombstone_count":  cs.tombstoneCount,
		"namespace_count":  cs.namespaceCount,
		"peer_count":       cs.peerCount,
		"quorum_locked":    cs.quorumLocked,
		"host_locked":      cs.hostLocked,
		"operator_locked":  cs.operatorLocked,
		"function_locked":  cs.functionLocked,
		"history_records":  cs.historyRecords,
		"schedule_records": cs.scheduleRecords,
	}
}

// TombstoneCount returns the current tombstone count.
func (cs *ClusterStats) TombstoneCount() int {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.tombstoneCount
}

// StatsHandler returns an http.HandlerFunc that serves cluster stats as JSON.
func StatsHandler(cs *ClusterStats) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		snap := cs.Snapshot()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(snap); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}
}
