package edge

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth_Default(t *testing.T) {
	if !NewHealthChecker().IsHealthy() {
		t.Error("expected healthy")
	}
}

func TestHealth_Set(t *testing.T) {
	hc := NewHealthChecker()
	hc.SetHealthy(false)
	if hc.IsHealthy() {
		t.Error("expected unhealthy")
	}
}

func TestHealth_HandlerOK(t *testing.T) {
	w := httptest.NewRecorder()
	NewHealthChecker().Handler(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != 200 || w.Body.String() != "ok" {
		t.Errorf("got %d %q", w.Code, w.Body.String())
	}
}

func TestHealth_Handler503(t *testing.T) {
	hc := NewHealthChecker()
	hc.SetHealthy(false)
	w := httptest.NewRecorder()
	hc.Handler(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != 503 {
		t.Errorf("got %d", w.Code)
	}
}

func TestHealth_MethodNotAllowed(t *testing.T) {
	w := httptest.NewRecorder()
	NewHealthChecker().Handler(w, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if w.Code != 405 {
		t.Errorf("got %d", w.Code)
	}
}
