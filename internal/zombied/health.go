package zombied

import (
	"net/http"
	"sync/atomic"
)

// HealthChecker tracks whether the zombied runtime is healthy.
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
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if hc.IsHealthy() {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok\n"))
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("unhealthy\n"))
	}
}
