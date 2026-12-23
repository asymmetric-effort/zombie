package stats

import (
	"net/http"
)

// HealthHandler serves the GET /healthz endpoint, returning 200 OK when the
// service is running.
type HealthHandler struct {
	router *Router
}

// NewHealthHandler creates a HealthHandler backed by the given Router.
func NewHealthHandler(router *Router) *HealthHandler {
	return &HealthHandler{router: router}
}

// ServeHTTP implements http.Handler.
func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}
