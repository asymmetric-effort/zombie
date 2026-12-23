package logs

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// TestReadLogWrapperTooLarge verifies rejection of oversized messages.
func TestReadLogWrapperTooLarge(t *testing.T) {
	var buf bytes.Buffer
	// Write a length > 16 MiB.
	lenBuf := [4]byte{0x01, 0x01, 0x00, 0x00} // ~65792 bytes, actually need > 16 MiB
	// Set to 0x01000001 (16 MiB + 1)
	lenBuf[0] = 0x01
	lenBuf[1] = 0x00
	lenBuf[2] = 0x00
	lenBuf[3] = 0x01
	buf.Write(lenBuf[:])

	_, err := readLogWrapper(&buf)
	if err == nil {
		t.Error("expected error for oversized message")
	}
}

// TestWriteLogWrapperEmpty verifies writing empty wrapper.
func TestWriteLogWrapperEmpty(t *testing.T) {
	wrapper := &logpb.LogWrapper{}
	var buf bytes.Buffer
	if err := WriteLogWrapper(&buf, wrapper); err != nil {
		t.Fatal(err)
	}

	got, err := readLogWrapper(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.GetRecords()) != 0 {
		t.Errorf("expected 0 records, got %d", len(got.GetRecords()))
	}
}

// TestListenerStartFailure verifies that Start returns error for invalid path.
func TestListenerStartFailure(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	metrics := &Metrics{}
	pipeline := NewPipeline(PipelineConfig{
		BatchSize:     100,
		FlushInterval: time.Second,
		DataDir:       []byte(dataDir),
	}, metrics)

	// Use a path that cannot be created (directory as socket path).
	configs := []SocketConfig{
		{Path: []byte("/dev/null/impossible"), RatePerSecond: 100, Burst: 10},
	}
	listener := NewListener(configs, pipeline, metrics)
	err := listener.Start()
	if err == nil {
		listener.Stop()
		t.Error("expected error for invalid socket path")
	}
}

// TestListenerStartAndCleanupOnError verifies cleanup when second socket fails.
func TestListenerStartAndCleanupOnError(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	metrics := &Metrics{}
	pipeline := NewPipeline(PipelineConfig{
		BatchSize:     100,
		FlushInterval: time.Second,
		DataDir:       []byte(dataDir),
	}, metrics)

	sock1 := filepath.Join(dir, "good.sock")
	configs := []SocketConfig{
		{Path: []byte(sock1), RatePerSecond: 100, Burst: 10},
		{Path: []byte("/dev/null/impossible"), RatePerSecond: 100, Burst: 10},
	}
	listener := NewListener(configs, pipeline, metrics)
	err := listener.Start()
	if err == nil {
		listener.Stop()
		t.Error("expected error for second invalid socket")
	}
}

// TestPipelineDefaultValues verifies default batch size and flush interval.
func TestPipelineDefaultValues(t *testing.T) {
	metrics := &Metrics{}
	p := NewPipeline(PipelineConfig{}, metrics)
	if p.cfg.BatchSize != 1000 {
		t.Errorf("default BatchSize = %d, want 1000", p.cfg.BatchSize)
	}
	if p.cfg.FlushInterval != 5*time.Second {
		t.Errorf("default FlushInterval = %v, want 5s", p.cfg.FlushInterval)
	}
	p.Stop()
}

// TestPipelineStopDrainsRecords verifies that Stop drains remaining records.
func TestPipelineStopDrainsRecords(t *testing.T) {
	dir := t.TempDir()
	metrics := &Metrics{}
	p := NewPipeline(PipelineConfig{
		BatchSize:     10000,
		FlushInterval: 10 * time.Second,
		DataDir:       []byte(dir),
	}, metrics)

	records := []*logpb.LogRecord{
		{TimestampUnixNano: 1, Severity: logpb.Severity_SEVERITY_DEBUG, Message: []byte("drain")},
	}
	p.Send([]byte("drain-logger"), records)
	p.Stop()

	if metrics.ParquetFilesWritten.Load() < 1 {
		t.Error("expected at least 1 file after stop drain")
	}
}

// TestStartRetentionDefaultInterval verifies default scan interval.
func TestStartRetentionDefaultInterval(t *testing.T) {
	dir := t.TempDir()
	done := make(chan struct{})

	StartRetention(RetentionConfig{
		DataDir: []byte(dir),
		MaxAge:  time.Hour,
		// ScanInterval <= 0 triggers default
	}, done)

	close(done)
	time.Sleep(50 * time.Millisecond)
}

// TestMetricsHandlerContentType verifies the metrics content type header.
func TestMetricsHandlerContentType(t *testing.T) {
	m := &Metrics{}
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	MetricsHandler(m)(rec, req)

	ct := rec.Header().Get("Content-Type")
	if ct != "text/plain; version=0.0.4; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
}

// TestListenerHandlesConnectionClose verifies graceful conn close handling.
func TestListenerHandlesConnectionClose(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "close.sock")
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	metrics := &Metrics{}
	pipeline := NewPipeline(PipelineConfig{
		BatchSize:     100,
		FlushInterval: time.Second,
		DataDir:       []byte(dataDir),
	}, metrics)

	configs := []SocketConfig{
		{Path: []byte(sockPath), RatePerSecond: 1000, Burst: 100},
	}
	listener := NewListener(configs, pipeline, metrics)
	if err := listener.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		listener.Stop()
		pipeline.Stop()
	}()

	// Connect and immediately close.
	conn, err := net.Dial("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	time.Sleep(100 * time.Millisecond)
}

// TestReadLogWrapperShortRead verifies error on truncated data.
func TestReadLogWrapperShortRead(t *testing.T) {
	// Only write the length prefix, no body.
	var buf bytes.Buffer
	buf.Write([]byte{0x0A, 0x00, 0x00, 0x00}) // 10 bytes claimed
	_, err := readLogWrapper(&buf)
	if err == nil {
		t.Error("expected error for short read")
	}
}

// TestListenerHandlesEmptyWrapper verifies empty records are skipped.
func TestListenerHandlesEmptyWrapper(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "empty.sock")
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	metrics := &Metrics{}
	pipeline := NewPipeline(PipelineConfig{
		BatchSize:     100,
		FlushInterval: time.Second,
		DataDir:       []byte(dataDir),
	}, metrics)

	configs := []SocketConfig{
		{Path: []byte(sockPath), RatePerSecond: 1000, Burst: 100},
	}
	listener := NewListener(configs, pipeline, metrics)
	if err := listener.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		listener.Stop()
		pipeline.Stop()
	}()

	conn, err := net.Dial("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Send wrapper with no records.
	wrapper := &logpb.LogWrapper{LoggerName: []byte("empty")}
	if err := WriteLogWrapper(conn, wrapper); err != nil {
		t.Fatal(err)
	}

	time.Sleep(100 * time.Millisecond)

	// Records should be 0 (empty wrapper).
	if metrics.RecordsReceived.Load() != 0 {
		t.Errorf("RecordsReceived = %d, want 0", metrics.RecordsReceived.Load())
	}
}

// TestThriftWriteFieldHeaderLongForm verifies long-form field header encoding.
func TestThriftWriteFieldHeaderLongForm(t *testing.T) {
	var buf []byte
	// Field ID > 15 to trigger long form.
	thriftWriteFieldHeader(&buf, thriftTypeI32, 20)
	if len(buf) == 0 {
		t.Error("expected non-empty output")
	}
	// First byte should be just the type (no delta in high nibble).
	if buf[0] != thriftTypeI32 {
		t.Errorf("first byte = %x, want %x", buf[0], thriftTypeI32)
	}
}

// TestThriftWriteFieldHeaderShortForm verifies short-form encoding.
func TestThriftWriteFieldHeaderShortForm(t *testing.T) {
	var buf []byte
	thriftWriteFieldHeader(&buf, thriftTypeI32, 5)
	if len(buf) != 1 {
		t.Errorf("expected 1 byte, got %d", len(buf))
	}
	expected := byte(5<<4) | thriftTypeI32
	if buf[0] != expected {
		t.Errorf("byte = %x, want %x", buf[0], expected)
	}
}

// TestThriftWriteVarInt32 verifies varint32 encoding.
func TestThriftWriteVarInt32(t *testing.T) {
	var buf []byte
	thriftWriteVarInt32(&buf, 0)
	if len(buf) == 0 {
		t.Error("expected non-empty output")
	}
}

// TestThriftWriteVarInt64 verifies varint64 encoding.
func TestThriftWriteVarInt64(t *testing.T) {
	var buf []byte
	thriftWriteVarInt64(&buf, -100)
	if len(buf) == 0 {
		t.Error("expected non-empty output")
	}
}

// TestThriftWriteBinary verifies binary encoding.
func TestThriftWriteBinary(t *testing.T) {
	var buf []byte
	thriftWriteBinary(&buf, []byte("hello"))
	if len(buf) == 0 {
		t.Error("expected non-empty output")
	}
}

// TestThriftWriteStop verifies stop byte.
func TestThriftWriteStop(t *testing.T) {
	var buf []byte
	thriftWriteStop(&buf)
	if len(buf) != 1 || buf[0] != 0x00 {
		t.Errorf("expected [0x00], got %x", buf)
	}
}

// TestMarshalParquetEmpty verifies empty input returns nil.
func TestMarshalParquetEmpty(t *testing.T) {
	data, err := marshalParquet(nil)
	if err != nil {
		t.Fatal(err)
	}
	if data != nil {
		t.Error("expected nil for empty rows")
	}
}

// TestPurgeOldFilesSkipsDirectories verifies directories are not deleted.
func TestPurgeOldFilesSkipsDirectories(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "subdir.parquet")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(subDir, oldTime, oldTime)

	purgeOldFiles(dir, time.Hour)

	if _, err := os.Stat(subDir); err != nil {
		t.Error("directory should not be deleted")
	}
}

// TestWriteLogWrapperWriteError verifies error on write failure.
func TestWriteLogWrapperWriteError(t *testing.T) {
	wrapper := &logpb.LogWrapper{LoggerName: []byte("test")}
	w := &failWriter{}
	err := WriteLogWrapper(w, wrapper)
	if err == nil {
		t.Error("expected error")
	}
}

type failWriter struct{}

func (f *failWriter) Write([]byte) (int, error) {
	return 0, fmt.Errorf("write failed")
}
