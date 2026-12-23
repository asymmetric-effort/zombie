package log

import (
	"sync"
	"time"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

var (
	mu      sync.Mutex
	records []*logpb.LogRecord
)

// Emergency logs a message at RFC 5424 Emergency severity.
func Emergency(message []byte, data map[string][]byte) {
	addRecord(logpb.Severity_SEVERITY_EMERGENCY, message, data)
}

// Alert logs a message at RFC 5424 Alert severity.
func Alert(message []byte, data map[string][]byte) {
	addRecord(logpb.Severity_SEVERITY_ALERT, message, data)
}

// Critical logs a message at RFC 5424 Critical severity.
func Critical(message []byte, data map[string][]byte) {
	addRecord(logpb.Severity_SEVERITY_CRITICAL, message, data)
}

// Error logs a message at RFC 5424 Error severity.
func Error(message []byte, data map[string][]byte) {
	addRecord(logpb.Severity_SEVERITY_ERROR, message, data)
}

// Warning logs a message at RFC 5424 Warning severity.
func Warning(message []byte, data map[string][]byte) {
	addRecord(logpb.Severity_SEVERITY_WARNING, message, data)
}

// Notice logs a message at RFC 5424 Notice severity.
func Notice(message []byte, data map[string][]byte) {
	addRecord(logpb.Severity_SEVERITY_NOTICE, message, data)
}

// Informational logs a message at RFC 5424 Informational severity.
func Informational(message []byte, data map[string][]byte) {
	addRecord(logpb.Severity_SEVERITY_INFORMATIONAL, message, data)
}

// Debug logs a message at RFC 5424 Debug severity.
func Debug(message []byte, data map[string][]byte) {
	addRecord(logpb.Severity_SEVERITY_DEBUG, message, data)
}

// addRecord creates a log record and appends it to the buffer.
func addRecord(severity logpb.Severity, message []byte, data map[string][]byte) {
	structuredData := make(map[string][]byte, len(data))
	for k, v := range data {
		structuredData[k] = v
	}

	record := &logpb.LogRecord{
		TimestampUnixNano: time.Now().UnixNano(),
		Severity:          severity,
		Message:           message,
		StructuredData:    structuredData,
	}

	mu.Lock()
	records = append(records, record)
	mu.Unlock()
}

// RecordCount returns the number of buffered log records. Used for testing.
func RecordCount() int {
	mu.Lock()
	defer mu.Unlock()
	return len(records)
}

// Reset clears the log buffer. Used for testing.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	records = nil
}
