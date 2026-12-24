package edge

import (
	"net/http"
	"sync/atomic"
)

// HealthChecker tracks whether the zombie-edge service is healthy.
type HealthChecker struct {
	healthy atomic.Bool
}

// NewHealthChecker creates a HealthChecker that starts in a healthy state.
func NewHealthChecker() *HealthChecker {
	hc := &HealthChecker{}
	hc.healthy.Store(true)
	return hc
}

// SetHealthy sets the health status.
func (hc *HealthChecker) SetHealthy(ok bool) { hc.healthy.Store(ok) }

// IsHealthy reports the current health status.
func (hc *HealthChecker) IsHealthy() bool { return hc.healthy.Load() }

// Handler is an http.HandlerFunc for GET /healthz.
func (hc *HealthChecker) Handler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("method not allowed"))
		return
	}
	if hc.IsHealthy() {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
		return
	}
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte("unhealthy"))
}
