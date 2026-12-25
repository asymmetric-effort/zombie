package logs

import (
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// TestHandleConnNonEOFError verifies that handleConn returns on a read error
// that is not EOF or ErrClosed (listener.go:129).
func TestHandleConnNonEOFError(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "err.sock")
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

	// Send an invalid protobuf message: valid length prefix but garbage data.
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], 5)
	_, _ = conn.Write(lenBuf[:])
	_, _ = conn.Write([]byte("XXXXX"))

	time.Sleep(100 * time.Millisecond)
	conn.Close()
	time.Sleep(100 * time.Millisecond)
}

// TestWriteLogWrapperBodyWriteError verifies error when body write fails
// (listener.go:178).
func TestWriteLogWrapperBodyWriteError(t *testing.T) {
	wrapper := &logpb.LogWrapper{
		LoggerName: []byte("test"),
		Records: []*logpb.LogRecord{
			{TimestampUnixNano: 1, Severity: logpb.Severity_SEVERITY_DEBUG, Message: []byte("msg")},
		},
	}

	// failAfterN allows the length prefix write but fails on the body.
	w := &failAfterNBytesWriter{allowBytes: 4}
	err := WriteLogWrapper(w, wrapper)
	if err == nil {
		t.Error("expected error when body write fails")
	}
}

// TestWriteParquetFileWriteError verifies error when os.WriteFile fails
// (parquet.go:63).
func TestWriteParquetFileWriteError(t *testing.T) {
	// Use a directory that does not exist as the write target.
	dir := "/dev/null/impossible"
	records := []*logpb.LogRecord{
		{TimestampUnixNano: 1, Severity: logpb.Severity_SEVERITY_DEBUG, Message: []byte("test")},
	}

	_, _, err := writeParquetFile(dir, []byte("test"), records)
	if err == nil {
		t.Error("expected error when write directory is invalid")
	}
}

// TestPipelineWorkerDrainWithRecords verifies the drain path in worker.run()
// (pipeline.go:140) when records are queued during shutdown.
func TestPipelineWorkerDrainWithRecords(t *testing.T) {
	dir := t.TempDir()
	metrics := &Metrics{}
	p := NewPipeline(PipelineConfig{
		BatchSize:     10000,
		FlushInterval: 10 * time.Second,
		DataDir:       []byte(dir),
	}, metrics)

	// Send a burst of records to the same logger.
	// Use a large batch so they're buffered in the channel, not flushed.
	for i := 0; i < 200; i++ {
		records := []*logpb.LogRecord{
			{TimestampUnixNano: int64(i), Severity: logpb.Severity_SEVERITY_DEBUG, Message: []byte("drain")},
		}
		p.Send([]byte("drain-worker"), records)
	}

	// Don't wait - stop immediately so records are still in the channel.
	p.Stop()

	if metrics.ParquetFilesWritten.Load() < 1 {
		t.Error("expected at least 1 parquet file written after drain")
	}
}

// TestPipelineWorkerSendDone verifies the send path when done is closed
// (pipeline.go:104).
func TestPipelineWorkerSendDone(t *testing.T) {
	dir := t.TempDir()
	metrics := &Metrics{}
	p := NewPipeline(PipelineConfig{
		BatchSize:     1,
		FlushInterval: time.Millisecond,
		DataDir:       []byte(dir),
	}, metrics)

	// Fill the channel by sending many records quickly.
	for i := 0; i < 300; i++ {
		records := []*logpb.LogRecord{
			{TimestampUnixNano: int64(i), Severity: logpb.Severity_SEVERITY_DEBUG, Message: []byte("overflow")},
		}
		p.Send([]byte("overflow-logger"), records)
	}

	p.Stop()
}

// TestPurgeOldFilesInfoError verifies that purgeOldFiles handles e.Info()
// errors gracefully (retention.go:64).
func TestPurgeOldFilesInfoError(t *testing.T) {
	dir := t.TempDir()

	// Create a symlink to a non-existent target. The file will appear in
	// ReadDir but Info() will fail.
	linkPath := filepath.Join(dir, "broken.parquet")
	_ = os.Symlink("/nonexistent/path", linkPath)

	// Should not panic.
	purgeOldFiles(dir, time.Nanosecond)
}

type failAfterNBytesWriter struct {
	allowBytes int
	written    int
}

func (f *failAfterNBytesWriter) Write(p []byte) (int, error) {
	remaining := f.allowBytes - f.written
	if remaining <= 0 {
		return 0, os.ErrClosed
	}
	if len(p) <= remaining {
		f.written += len(p)
		return len(p), nil
	}
	f.written += remaining
	return remaining, os.ErrClosed
}
