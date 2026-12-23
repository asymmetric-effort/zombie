package cron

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
	if rec.Body.String() != "unhealthy" {
		t.Errorf("body = %q, want %q", rec.Body.String(), "unhealthy")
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

// TestHealthCheckerDefaultState verifies the default state is healthy.
func TestHealthCheckerDefaultState(t *testing.T) {
	hc := NewHealthChecker()
	if !hc.IsHealthy() {
		t.Error("default state should be healthy")
	}
}
