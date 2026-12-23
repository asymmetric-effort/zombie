package cron

import (
	"net/http"
	"sync/atomic"
)

// HealthChecker tracks whether the zombie-cron service is healthy.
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
func (hc *HealthChecker) SetHealthy(ok bool) {
	hc.healthy.Store(ok)
}

// IsHealthy reports the current health status.
func (hc *HealthChecker) IsHealthy() bool {
	return hc.healthy.Load()
}

// HealthHandler returns an http.HandlerFunc for GET /healthz that returns
// 200 when healthy and 503 when unhealthy.
func HealthHandler(hc *HealthChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if hc.IsHealthy() {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("unhealthy"))
	}
}
