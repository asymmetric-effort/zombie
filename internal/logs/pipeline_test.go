package logs

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// TestPipelineBatchFlush verifies that the pipeline writes a Parquet file
// after reaching the batch size.
func TestPipelineBatchFlush(t *testing.T) {
	dir := t.TempDir()
	metrics := &Metrics{}

	p := NewPipeline(PipelineConfig{
		BatchSize:     2,
		FlushInterval: 10 * time.Second,
		DataDir:       []byte(dir),
	}, metrics)

	records := []*logpb.LogRecord{
		{
			TimestampUnixNano: time.Now().UnixNano(),
			Severity:          logpb.Severity_SEVERITY_INFORMATIONAL,
			Message:           []byte("batch-1"),
		},
		{
			TimestampUnixNano: time.Now().UnixNano(),
			Severity:          logpb.Severity_SEVERITY_DEBUG,
			Message:           []byte("batch-2"),
		},
	}

	p.Send([]byte("test-logger"), records)

	// Allow time for the worker to process.
	time.Sleep(200 * time.Millisecond)
	p.Stop()

	if got := metrics.ParquetFilesWritten.Load(); got < 1 {
		t.Errorf("ParquetFilesWritten = %d, want >= 1", got)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".parquet" {
			found = true
		}
	}
	if !found {
		t.Error("no .parquet files found in data directory")
	}
}

// TestPipelineTimerFlush verifies that partial batches are flushed by the
// timer.
func TestPipelineTimerFlush(t *testing.T) {
	dir := t.TempDir()
	metrics := &Metrics{}

	p := NewPipeline(PipelineConfig{
		BatchSize:     1000,
		FlushInterval: 50 * time.Millisecond,
		DataDir:       []byte(dir),
	}, metrics)

	records := []*logpb.LogRecord{
		{
			TimestampUnixNano: time.Now().UnixNano(),
			Severity:          logpb.Severity_SEVERITY_WARNING,
			Message:           []byte("timer-flush"),
		},
	}

	p.Send([]byte("timer-logger"), records)

	// Wait longer than the flush interval.
	time.Sleep(200 * time.Millisecond)
	p.Stop()

	if got := metrics.ParquetFilesWritten.Load(); got < 1 {
		t.Errorf("ParquetFilesWritten = %d, want >= 1", got)
	}
}

// TestPipelinePerLoggerIsolation verifies that two loggers produce
// separate files.
func TestPipelinePerLoggerIsolation(t *testing.T) {
	dir := t.TempDir()
	metrics := &Metrics{}

	p := NewPipeline(PipelineConfig{
		BatchSize:     1,
		FlushInterval: 50 * time.Millisecond,
		DataDir:       []byte(dir),
	}, metrics)

	r1 := []*logpb.LogRecord{
		{TimestampUnixNano: 1, Severity: logpb.Severity_SEVERITY_DEBUG, Message: []byte("a")},
	}
	r2 := []*logpb.LogRecord{
		{TimestampUnixNano: 2, Severity: logpb.Severity_SEVERITY_DEBUG, Message: []byte("b")},
	}

	p.Send([]byte("logger-a"), r1)
	p.Send([]byte("logger-b"), r2)

	time.Sleep(200 * time.Millisecond)
	p.Stop()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	countA := 0
	countB := 0
	for _, e := range entries {
		name := e.Name()
		if len(name) >= 8 && name[:8] == "logger-a" {
			countA++
		}
		if len(name) >= 8 && name[:8] == "logger-b" {
			countB++
		}
	}

	if countA == 0 {
		t.Error("no files for logger-a")
	}
	if countB == 0 {
		t.Error("no files for logger-b")
	}
}
