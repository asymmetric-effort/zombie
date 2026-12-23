package logs

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestHealthHandlerHealthy verifies that a healthy checker returns 200.
func TestHealthHandlerHealthy(t *testing.T) {
	hc := NewHealthChecker()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	HealthHandler(hc)(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "ok" {
		t.Errorf("body = %q, want %q", rec.Body.String(), "ok")
	}
}

// TestHealthHandlerUnhealthy verifies that an unhealthy checker returns 503.
func TestHealthHandlerUnhealthy(t *testing.T) {
	hc := NewHealthChecker()
	hc.SetHealthy(false)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	HealthHandler(hc)(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

// TestMetricsHandler verifies the Prometheus-format metrics output.
func TestMetricsHandler(t *testing.T) {
	m := &Metrics{}
	m.RecordsReceived.Store(42)
	m.RecordsDropped.Store(3)
	m.ParquetFilesWritten.Store(7)
	m.BytesWritten.Store(1024)

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()

	MetricsHandler(m)(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	body := rec.Body.String()

	expected := []string{
		"zombie_logs_records_received_total 42",
		"zombie_logs_records_dropped_total 3",
		"zombie_logs_parquet_files_written_total 7",
		"zombie_logs_bytes_written_total 1024",
	}

	for _, want := range expected {
		found := false
		for _, line := range splitLines(body) {
			if line == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing metric line: %q", want)
		}
	}
}

// TestHealthCheckerToggle verifies setting and reading health status.
func TestHealthCheckerToggle(t *testing.T) {
	hc := NewHealthChecker()
	if !hc.IsHealthy() {
		t.Error("new checker should be healthy")
	}
	hc.SetHealthy(false)
	if hc.IsHealthy() {
		t.Error("checker should be unhealthy after SetHealthy(false)")
	}
	hc.SetHealthy(true)
	if !hc.IsHealthy() {
		t.Error("checker should be healthy after SetHealthy(true)")
	}
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
