package zombied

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
	if rec.Body.String() != "ok\n" {
		t.Errorf("body = %q, want %q", rec.Body.String(), "ok\n")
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
	if rec.Body.String() != "unhealthy\n" {
		t.Errorf("body = %q, want %q", rec.Body.String(), "unhealthy\n")
	}
}

// TestHealthHandlerMethodNotAllowed verifies POST returns 405.
func TestHealthHandlerMethodNotAllowed(t *testing.T) {
	hc := NewHealthChecker()

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()

	HealthHandler(hc)(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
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

// TestHealthHandlerContentType verifies the Content-Type header.
func TestHealthHandlerContentType(t *testing.T) {
	hc := NewHealthChecker()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	HealthHandler(hc)(rec, req)

	ct := rec.Header().Get("Content-Type")
	if ct != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/plain; charset=utf-8", ct)
	}
}
