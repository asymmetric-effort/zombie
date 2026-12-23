package health

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestCheckerHealthy verifies healthy status and HTTP 200.
func TestCheckerHealthy(t *testing.T) {
	c := NewChecker()
	if !c.IsHealthy() {
		t.Error("should start healthy")
	}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	Handler(c)(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "ok" {
		t.Errorf("body = %q, want %q", rec.Body.String(), "ok")
	}
}

// TestCheckerUnhealthy verifies unhealthy status and HTTP 503.
func TestCheckerUnhealthy(t *testing.T) {
	c := NewChecker()
	c.SetHealthy(false)

	if c.IsHealthy() {
		t.Error("should be unhealthy")
	}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	Handler(c)(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if rec.Body.String() != "unhealthy" {
		t.Errorf("body = %q, want %q", rec.Body.String(), "unhealthy")
	}
}

// TestClusterStatsUpdate verifies stats update and snapshot.
func TestClusterStatsUpdate(t *testing.T) {
	cs := NewClusterStats()
	cs.Update(2, 5, 3, true, false, false, 1, 10, 20)

	snap := cs.Snapshot()
	if snap["tombstone_count"] != 2 {
		t.Errorf("tombstone_count = %v, want 2", snap["tombstone_count"])
	}
	if snap["namespace_count"] != 5 {
		t.Errorf("namespace_count = %v, want 5", snap["namespace_count"])
	}
	if snap["peer_count"] != 3 {
		t.Errorf("peer_count = %v, want 3", snap["peer_count"])
	}
	if snap["quorum_locked"] != true {
		t.Errorf("quorum_locked = %v, want true", snap["quorum_locked"])
	}
	if snap["host_locked"] != false {
		t.Errorf("host_locked = %v, want false", snap["host_locked"])
	}
}

// TestTombstoneCount verifies individual tombstone count accessor.
func TestTombstoneCount(t *testing.T) {
	cs := NewClusterStats()
	cs.Update(7, 0, 0, false, false, false, 0, 0, 0)

	if cs.TombstoneCount() != 7 {
		t.Errorf("TombstoneCount = %d, want 7", cs.TombstoneCount())
	}
}

// TestStatsHandler verifies the JSON stats endpoint.
func TestStatsHandler(t *testing.T) {
	cs := NewClusterStats()
	cs.Update(1, 2, 3, false, false, false, 0, 5, 10)

	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	rec := httptest.NewRecorder()
	StatsHandler(cs)(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	ct := rec.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if body["tombstone_count"].(float64) != 1 {
		t.Errorf("tombstone_count = %v", body["tombstone_count"])
	}
	if body["schedule_records"].(float64) != 10 {
		t.Errorf("schedule_records = %v", body["schedule_records"])
	}
}

// TestStatsHandlerEmpty verifies stats endpoint with default values.
func TestStatsHandlerEmpty(t *testing.T) {
	cs := NewClusterStats()

	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	rec := httptest.NewRecorder()
	StatsHandler(cs)(rec, req)

	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if body["tombstone_count"].(float64) != 0 {
		t.Errorf("tombstone_count = %v, want 0", body["tombstone_count"])
	}
}
