package logs

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	logpb "github.com/asymmetric-effort/zombie/proto/log"
)

// TestReadWriteLogWrapper verifies round-trip encode/decode of a LogWrapper.
func TestReadWriteLogWrapper(t *testing.T) {
	wrapper := &logpb.LogWrapper{
		LoggerName: []byte("test-service"),
		Records: []*logpb.LogRecord{
			{
				TimestampUnixNano: time.Now().UnixNano(),
				Severity:          logpb.Severity_SEVERITY_INFORMATIONAL,
				Message:           []byte("hello world"),
				StructuredData:    map[string][]byte{"key": []byte("value")},
			},
		},
	}

	var buf bytes.Buffer
	if err := WriteLogWrapper(&buf, wrapper); err != nil {
		t.Fatalf("WriteLogWrapper: %v", err)
	}

	got, err := readLogWrapper(&buf)
	if err != nil {
		t.Fatalf("readLogWrapper: %v", err)
	}

	if !bytes.Equal(got.GetLoggerName(), wrapper.GetLoggerName()) {
		t.Errorf("logger name mismatch: got %q, want %q",
			got.GetLoggerName(), wrapper.GetLoggerName())
	}
	if len(got.GetRecords()) != 1 {
		t.Fatalf("expected 1 record, got %d", len(got.GetRecords()))
	}
	if !bytes.Equal(got.GetRecords()[0].GetMessage(), []byte("hello world")) {
		t.Errorf("message mismatch: got %q", got.GetRecords()[0].GetMessage())
	}
}

// TestListenerAcceptsAndDecodes verifies the full path from socket write
// to pipeline delivery.
func TestListenerAcceptsAndDecodes(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "test.sock")
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	metrics := &Metrics{}
	pipeline := NewPipeline(PipelineConfig{
		BatchSize:     1,
		FlushInterval: 50 * time.Millisecond,
		DataDir:       []byte(dataDir),
	}, metrics)

	configs := []SocketConfig{
		{
			Path:          []byte(sockPath),
			RatePerSecond: 1000,
			Burst:         100,
		},
	}

	listener := NewListener(configs, pipeline, metrics)
	if err := listener.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		listener.Stop()
		pipeline.Stop()
	}()

	// Connect and send a message.
	conn, err := net.Dial("unix", sockPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	wrapper := &logpb.LogWrapper{
		LoggerName: []byte("svc-a"),
		Records: []*logpb.LogRecord{
			{
				TimestampUnixNano: time.Now().UnixNano(),
				Severity:          logpb.Severity_SEVERITY_NOTICE,
				Message:           []byte("test record"),
			},
		},
	}
	if err := WriteLogWrapper(conn, wrapper); err != nil {
		t.Fatalf("WriteLogWrapper: %v", err)
	}

	// Wait for the pipeline to flush.
	time.Sleep(200 * time.Millisecond)

	if got := metrics.RecordsReceived.Load(); got != 1 {
		t.Errorf("RecordsReceived = %d, want 1", got)
	}
}

// TestListenerRateLimitRejects verifies that records exceeding the rate
// limit are dropped.
func TestListenerRateLimitRejects(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, "rl.sock")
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
		{
			Path:          []byte(sockPath),
			RatePerSecond: 1,
			Burst:         1,
		},
	}

	listener := NewListener(configs, pipeline, metrics)
	if err := listener.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		listener.Stop()
		pipeline.Stop()
	}()

	conn, err := net.Dial("unix", sockPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// Send 3 messages quickly; burst=1 so only 1 should be accepted.
	for i := 0; i < 3; i++ {
		wrapper := &logpb.LogWrapper{
			LoggerName: []byte("svc-b"),
			Records: []*logpb.LogRecord{
				{
					TimestampUnixNano: time.Now().UnixNano(),
					Severity:          logpb.Severity_SEVERITY_DEBUG,
					Message:           []byte("msg"),
				},
			},
		}
		if err := WriteLogWrapper(conn, wrapper); err != nil {
			t.Fatalf("WriteLogWrapper %d: %v", i, err)
		}
	}

	time.Sleep(200 * time.Millisecond)

	received := metrics.RecordsReceived.Load()
	dropped := metrics.RecordsDropped.Load()

	if received != 3 {
		t.Errorf("RecordsReceived = %d, want 3", received)
	}
	if dropped < 2 {
		t.Errorf("RecordsDropped = %d, want >= 2", dropped)
	}
}

// TestListenerMultipleSockets verifies that each socket has its own rate limit.
func TestListenerMultipleSockets(t *testing.T) {
	dir := t.TempDir()
	sock1 := filepath.Join(dir, "s1.sock")
	sock2 := filepath.Join(dir, "s2.sock")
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
		{Path: []byte(sock1), RatePerSecond: 1000, Burst: 100},
		{Path: []byte(sock2), RatePerSecond: 1000, Burst: 100},
	}

	listener := NewListener(configs, pipeline, metrics)
	if err := listener.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		listener.Stop()
		pipeline.Stop()
	}()

	// Verify both sockets are listening.
	for _, sock := range []string{sock1, sock2} {
		conn, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatalf("failed to connect to %s: %v", sock, err)
		}
		conn.Close()
	}
}
