// Package health implements health check and cluster stats endpoints for
// zombie-cfg. The health check endpoint (GET /healthz) reports whether the
// service is operational. Cluster stats include tombstone count, namespace
// count, peer count, and lock status.
package health

import (
	"net/http"
	"sync/atomic"
)

// Checker tracks the health status of the zombie-cfg service.
type Checker struct {
	healthy atomic.Bool
}

// NewChecker creates a Checker that starts in a healthy state.
func NewChecker() *Checker {
	c := &Checker{}
	c.healthy.Store(true)
	return c
}

// SetHealthy updates the health status.
func (c *Checker) SetHealthy(ok bool) {
	c.healthy.Store(ok)
}

// IsHealthy reports the current health status.
func (c *Checker) IsHealthy() bool {
	return c.healthy.Load()
}

// Handler returns an http.HandlerFunc for the /healthz endpoint.
// It returns HTTP 200 when healthy and HTTP 503 when unhealthy.
func Handler(c *Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c.IsHealthy() {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("unhealthy"))
	}
}
