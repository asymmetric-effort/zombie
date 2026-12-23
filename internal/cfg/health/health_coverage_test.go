package health

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestStatsHandlerEncodesAllFields verifies that all fields are present in JSON.
func TestStatsHandlerEncodesAllFields(t *testing.T) {
	cs := NewClusterStats()
	cs.Update(1, 2, 3, true, true, true, 4, 5, 6)

	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	rec := httptest.NewRecorder()
	StatsHandler(cs)(rec, req)

	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	checks := map[string]float64{
		"tombstone_count":  1,
		"namespace_count":  2,
		"peer_count":       3,
		"function_locked":  4,
		"history_records":  5,
		"schedule_records": 6,
	}
	for key, want := range checks {
		if body[key].(float64) != want {
			t.Errorf("%s = %v, want %v", key, body[key], want)
		}
	}

	boolChecks := map[string]bool{
		"quorum_locked":   true,
		"host_locked":     true,
		"operator_locked": true,
	}
	for key, want := range boolChecks {
		if body[key].(bool) != want {
			t.Errorf("%s = %v, want %v", key, body[key], want)
		}
	}
}

// TestStatsHandlerWriteError simulates a write error in StatsHandler.
// The handler calls w.WriteHeader(500) on encode error. We verify the
// handler doesn't panic with a normal ResponseWriter.
func TestStatsHandlerNormalResponse(t *testing.T) {
	cs := NewClusterStats()

	// Use a custom writer that returns error on second write.
	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	w := &errorWriter{header: http.Header{}}
	StatsHandler(cs)(w, req)

	// Even if encode fails, should not panic.
}

// errorWriter is an http.ResponseWriter that fails on Write.
type errorWriter struct {
	header http.Header
	code   int
}

func (ew *errorWriter) Header() http.Header         { return ew.header }
func (ew *errorWriter) WriteHeader(code int)        { ew.code = code }
func (ew *errorWriter) Write(b []byte) (int, error) { return 0, io.ErrClosedPipe }

// TestCheckerToggle verifies toggling health back and forth.
func TestCheckerToggle(t *testing.T) {
	c := NewChecker()
	if !c.IsHealthy() {
		t.Error("should start healthy")
	}

	c.SetHealthy(false)
	if c.IsHealthy() {
		t.Error("should be unhealthy")
	}

	c.SetHealthy(true)
	if !c.IsHealthy() {
		t.Error("should be healthy again")
	}
}
