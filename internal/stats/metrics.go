package stats

import (
	"fmt"
	"net/http"
)

// MetricsHandler serves the GET /metrics endpoint in Prometheus exposition
// format. It reports: messages received, messages dropped, Parquet files
// written, bytes written, and namespace count.
type MetricsHandler struct {
	router *Router
}

// NewMetricsHandler creates a MetricsHandler backed by the given Router.
func NewMetricsHandler(router *Router) *MetricsHandler {
	return &MetricsHandler{router: router}
}

// ServeHTTP implements http.Handler.
func (m *MetricsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = fmt.Fprintf(w, "# HELP zombie_stats_messages_received_total Total stats messages received.\n")
	_, _ = fmt.Fprintf(w, "# TYPE zombie_stats_messages_received_total counter\n")
	_, _ = fmt.Fprintf(w, "zombie_stats_messages_received_total %d\n", m.router.Received())
	_, _ = fmt.Fprintf(w, "# HELP zombie_stats_messages_dropped_total Total stats messages dropped by rate limiting.\n")
	_, _ = fmt.Fprintf(w, "# TYPE zombie_stats_messages_dropped_total counter\n")
	_, _ = fmt.Fprintf(w, "zombie_stats_messages_dropped_total %d\n", m.router.Dropped())
	_, _ = fmt.Fprintf(w, "# HELP zombie_stats_parquet_files_written_total Total Parquet files written.\n")
	_, _ = fmt.Fprintf(w, "# TYPE zombie_stats_parquet_files_written_total counter\n")
	_, _ = fmt.Fprintf(w, "zombie_stats_parquet_files_written_total %d\n", m.router.ParquetFilesWritten())
	_, _ = fmt.Fprintf(w, "# HELP zombie_stats_parquet_bytes_written_total Total bytes written to Parquet files.\n")
	_, _ = fmt.Fprintf(w, "# TYPE zombie_stats_parquet_bytes_written_total counter\n")
	_, _ = fmt.Fprintf(w, "zombie_stats_parquet_bytes_written_total %d\n", m.router.ParquetBytesWritten())
	_, _ = fmt.Fprintf(w, "# HELP zombie_stats_namespaces_active Number of active namespaces.\n")
	_, _ = fmt.Fprintf(w, "# TYPE zombie_stats_namespaces_active gauge\n")
	_, _ = fmt.Fprintf(w, "zombie_stats_namespaces_active %d\n", m.router.NamespaceCount())
}
