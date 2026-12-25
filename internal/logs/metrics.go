package logs

import (
	"fmt"
	"net/http"
	"sync/atomic"
)

// Metrics tracks counters for the zombie-logs service. All fields are
// safe for concurrent use.
type Metrics struct {
	// RecordsReceived is the total number of log records received.
	RecordsReceived atomic.Int64

	// RecordsDropped is the total number of log records dropped due to
	// rate limiting.
	RecordsDropped atomic.Int64

	// RecordsSanitized is the total number of log records that contained
	// encryption-related content and were redacted.
	RecordsSanitized atomic.Int64

	// ParquetFilesWritten is the total number of Parquet files written.
	ParquetFilesWritten atomic.Int64

	// BytesWritten is the total number of bytes written to Parquet files.
	BytesWritten atomic.Int64
}

// MetricsHandler returns an http.HandlerFunc that renders Prometheus-format
// metrics from m.
func MetricsHandler(m *Metrics) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintf(w, "# HELP zombie_logs_records_received_total Total log records received.\n")
		fmt.Fprintf(w, "# TYPE zombie_logs_records_received_total counter\n")
		fmt.Fprintf(w, "zombie_logs_records_received_total %d\n", m.RecordsReceived.Load())
		fmt.Fprintf(w, "# HELP zombie_logs_records_dropped_total Total log records dropped by rate limiting.\n")
		fmt.Fprintf(w, "# TYPE zombie_logs_records_dropped_total counter\n")
		fmt.Fprintf(w, "zombie_logs_records_dropped_total %d\n", m.RecordsDropped.Load())
		fmt.Fprintf(w, "# HELP zombie_logs_records_sanitized_total Total log records redacted for encryption content.\n")
		fmt.Fprintf(w, "# TYPE zombie_logs_records_sanitized_total counter\n")
		fmt.Fprintf(w, "zombie_logs_records_sanitized_total %d\n", m.RecordsSanitized.Load())
		fmt.Fprintf(w, "# HELP zombie_logs_parquet_files_written_total Total Parquet files written.\n")
		fmt.Fprintf(w, "# TYPE zombie_logs_parquet_files_written_total counter\n")
		fmt.Fprintf(w, "zombie_logs_parquet_files_written_total %d\n", m.ParquetFilesWritten.Load())
		fmt.Fprintf(w, "# HELP zombie_logs_bytes_written_total Total bytes written to Parquet files.\n")
		fmt.Fprintf(w, "# TYPE zombie_logs_bytes_written_total counter\n")
		fmt.Fprintf(w, "zombie_logs_bytes_written_total %d\n", m.BytesWritten.Load())
	}
}
