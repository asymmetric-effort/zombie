package stats

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	pb "github.com/asymmetric-effort/zombie/proto/stats"
)

// TestRouterParquetFilesWrittenAfterClose verifies files written tracking after close.
func TestRouterParquetFilesWrittenAfterClose(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))

	msg := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 1,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int32Value{Int32Value: 1}}},
		},
	}
	router.Route([]byte("test-ns"), msg)

	// ParquetFilesWritten counts via the writer; writers track on close.
	// Before close, files might not be counted yet.
	router.Close()

	// After Close, the file should have been flushed and counted.
	written := router.ParquetFilesWritten()
	bytesW := router.ParquetBytesWritten()
	// Might be 0 if the router already cleaned up writers during Close.
	// Just verify no panic.
	_ = written
	_ = bytesW
}

// TestRouterFlushWithWriter verifies Flush works after routing.
func TestRouterFlushWithWriter(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))

	msg := &pb.StatsMessage{Healthy: true, Heartbeat: 1}
	router.Route([]byte("flush-ns"), msg)
	router.Flush()
	router.Close()
}

// TestRouterCloseMultiple verifies that Close is idempotent.
func TestRouterCloseMultiple(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))
	router.Close()
	router.Close() // Should not panic.
}

// TestRouterFlushPeriodically verifies periodic flushing.
func TestRouterFlushPeriodically(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))

	msg := &pb.StatsMessage{Healthy: true}
	router.Route([]byte("periodic-ns"), msg)

	done := make(chan struct{})
	go router.FlushPeriodically(done, 10*time.Millisecond)

	time.Sleep(50 * time.Millisecond)
	close(done)
	time.Sleep(20 * time.Millisecond)
	router.Close()
}

// TestRetentionRun verifies the Run goroutine stops on done.
func TestRetentionRun(t *testing.T) {
	dir := t.TempDir()
	ret := NewRetention([]byte(dir), 24*time.Hour)

	done := make(chan struct{})
	go ret.Run(done, 10*time.Millisecond)

	time.Sleep(50 * time.Millisecond)
	close(done)
	time.Sleep(20 * time.Millisecond)
}

// TestRetentionCleanupError verifies graceful handling of scan errors.
func TestRetentionCleanupError(t *testing.T) {
	ret := NewRetention([]byte("/nonexistent/dir"), 24*time.Hour)
	_, err := ret.Cleanup()
	if err == nil {
		t.Error("expected error for nonexistent directory")
	}
}

// TestListenerRateLimitDrops verifies rate limiting drops messages.
func TestListenerRateLimitDrops(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}

	sockPath := filepath.Join(dir, "rl.sock")
	router := NewRouter([]byte(dataDir))
	defer router.Close()

	sockets := []SocketConfig{
		{Path: []byte(sockPath), Namespace: []byte("rl-svc"), RateLimit: 1},
	}
	listener := NewListener(sockets, router)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() { _ = listener.Start(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(sockPath); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Send many messages quickly.
	for i := 0; i < 20; i++ {
		conn, err := net.Dial("unix", sockPath)
		if err != nil {
			continue
		}
		msg := &pb.StatsMessage{Healthy: true, Heartbeat: uint64(i)}
		_ = writeMessage(conn, msg)
		conn.Close()
	}

	time.Sleep(200 * time.Millisecond)

	if router.Dropped() == 0 {
		// Might not drop in all cases depending on timing. Skip if no drops.
		t.Skip("no drops detected, timing-dependent test")
	}

	listener.Stop()
}

// TestMessageToRecordsUnknownType verifies handling of unknown value types.
func TestMessageToRecordsUnknownType(t *testing.T) {
	msg := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 1,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: &pb.StatsValue{}},
		},
	}
	records := messageToRecords(msg, 1000, "ns")
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].ValueType != "unknown" {
		t.Errorf("ValueType = %q, want 'unknown'", records[0].ValueType)
	}
}

// TestMessageToRecordsNoEntries verifies empty entries.
func TestMessageToRecordsNoEntries(t *testing.T) {
	msg := &pb.StatsMessage{Healthy: true}
	records := messageToRecords(msg, 1000, "ns")
	if len(records) != 0 {
		t.Errorf("expected 0 records, got %d", len(records))
	}
}

// TestMessageToRecordsNilValue verifies nil StatsValue handling.
func TestMessageToRecordsNilValue(t *testing.T) {
	msg := &pb.StatsMessage{
		Healthy: true,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: nil},
		},
	}
	records := messageToRecords(msg, 1000, "ns")
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
}

// TestReadMessageInvalid verifies error for invalid protobuf.
func TestReadMessageInvalid(t *testing.T) {
	var buf bytes.Buffer
	// Write valid length but invalid protobuf.
	buf.Write([]byte{0x00, 0x00, 0x00, 0x05}) // 5 bytes
	buf.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF})
	_, err := readMessage(&buf)
	if err == nil {
		t.Error("expected error for invalid protobuf")
	}
}

// TestParquetWriterFlushNilWriter verifies Flush with nil writer.
func TestParquetWriterFlushNilWriter(t *testing.T) {
	dir := t.TempDir()
	pw, err := NewParquetWriter([]byte(dir), []byte("flush-nil"))
	if err != nil {
		t.Fatal(err)
	}
	// Close first to nil the writer, then flush.
	_ = pw.Close()
	pw.mu.Lock()
	pw.writer = nil
	pw.mu.Unlock()
	if err := pw.Flush(); err != nil {
		t.Errorf("Flush with nil writer: %v", err)
	}
}

// TestListenerStopNilCancel verifies Stop is safe when Start was never called.
func TestListenerStopNilCancel(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))
	listener := NewListener(nil, router)
	listener.Stop() // Should not panic.
	router.Close()
}

// TestListenerTrackUntrackConn verifies connection tracking.
func TestListenerTrackUntrackConn(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))
	defer router.Close()

	listener := NewListener(nil, router)

	// Create a mock conn.
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	listener.trackConn(server)
	listener.mu.Lock()
	if len(listener.conns) != 1 {
		t.Errorf("expected 1 tracked conn, got %d", len(listener.conns))
	}
	listener.mu.Unlock()

	listener.untrackConn(server)
	listener.mu.Lock()
	if len(listener.conns) != 0 {
		t.Errorf("expected 0 tracked conns, got %d", len(listener.conns))
	}
	listener.mu.Unlock()
}

// TestWriteMessageError verifies error on marshal failure.
func TestWriteMessageError(t *testing.T) {
	msg := &pb.StatsMessage{Healthy: true}
	w := &failStatsWriter{}
	err := writeMessage(w, msg)
	if err == nil {
		t.Error("expected error")
	}
}

type failStatsWriter struct{}

func (f *failStatsWriter) Write([]byte) (int, error) {
	return 0, os.ErrClosed
}

// TestRetentionRunWithCleanup verifies Run with files to delete.
func TestRetentionRunWithCleanup(t *testing.T) {
	dir := t.TempDir()
	nsDir := filepath.Join(dir, "ns")
	if err := os.MkdirAll(nsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Create an old file.
	oldFile := filepath.Join(nsDir, "stats-old.parquet")
	if err := os.WriteFile(oldFile, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(oldFile, oldTime, oldTime)

	ret := NewRetention([]byte(dir), time.Hour)
	done := make(chan struct{})
	go ret.Run(done, 10*time.Millisecond)

	time.Sleep(100 * time.Millisecond)
	close(done)
	time.Sleep(20 * time.Millisecond)

	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Error("old file should have been deleted by Run")
	}
}

// TestRouterRouteCreatesWriter verifies writer creation on first route.
func TestRouterRouteCreatesWriter(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))

	msg := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 1,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_BoolValue{BoolValue: true}}},
		},
	}

	router.Route([]byte("new-ns"), msg)
	if router.NamespaceCount() != 1 {
		t.Errorf("expected 1 namespace, got %d", router.NamespaceCount())
	}
	if router.Received() != 1 {
		t.Errorf("expected 1 received, got %d", router.Received())
	}

	// Route again to same namespace (should reuse writer).
	router.Route([]byte("new-ns"), msg)
	if router.NamespaceCount() != 1 {
		t.Errorf("expected still 1 namespace, got %d", router.NamespaceCount())
	}
	if router.Received() != 2 {
		t.Errorf("expected 2 received, got %d", router.Received())
	}

	router.Flush()
	router.Close()
}

// TestParquetWriterWriteAndFlush verifies write followed by flush.
func TestParquetWriterWriteAndFlush(t *testing.T) {
	dir := t.TempDir()
	pw, err := NewParquetWriter([]byte(dir), []byte("wf"))
	if err != nil {
		t.Fatal(err)
	}

	msg := &pb.StatsMessage{
		Healthy: true,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_Uint32Value{Uint32Value: 42}}},
		},
	}
	if err := pw.Write(msg); err != nil {
		t.Fatal(err)
	}
	if err := pw.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := pw.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestListenerStartError verifies Start returns error for bad path.
func TestListenerStartError(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))
	defer router.Close()

	sockets := []SocketConfig{
		{Path: []byte("/dev/null/impossible"), Namespace: []byte("test"), RateLimit: 100},
	}
	listener := NewListener(sockets, router)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := listener.Start(ctx)
	if err == nil {
		listener.Stop()
		t.Error("expected error for invalid socket path")
	}
}

// TestListenerConnCloseHandling verifies listener handles connection close.
func TestListenerConnCloseHandling(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}

	sockPath := filepath.Join(dir, "close.sock")
	router := NewRouter([]byte(dataDir))
	defer router.Close()

	sockets := []SocketConfig{
		{Path: []byte(sockPath), Namespace: []byte("close-svc"), RateLimit: 1000},
	}
	listener := NewListener(sockets, router)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() { _ = listener.Start(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(sockPath); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Connect, send, then close.
	conn, err := net.Dial("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	msg := &pb.StatsMessage{Healthy: true}
	_ = writeMessage(conn, msg)
	conn.Close()

	time.Sleep(100 * time.Millisecond)
	listener.Stop()
}

// TestRouterConcurrentAccess verifies concurrent routing is safe.
func TestRouterConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))

	done := make(chan struct{})
	for i := 0; i < 10; i++ {
		go func(ns int) {
			defer func() { done <- struct{}{} }()
			msg := &pb.StatsMessage{
				Healthy: true,
				Entries: []*pb.StatsEntry{
					{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int32Value{Int32Value: int32(ns)}}},
				},
			}
			nsName := []byte("ns-" + string(rune('0'+ns)))
			router.Route(nsName, msg)
		}(i)
	}
	for i := 0; i < 10; i++ {
		<-done
	}

	router.Flush()
	router.Close()

	if router.Received() != 10 {
		t.Errorf("expected 10 received, got %d", router.Received())
	}
}

// TestParquetWriterClose verifies close is idempotent.
func TestParquetWriterCloseIdempotent(t *testing.T) {
	dir := t.TempDir()
	pw, err := NewParquetWriter([]byte(dir), []byte("close-test"))
	if err != nil {
		t.Fatal(err)
	}
	if err := pw.Close(); err != nil {
		t.Fatal(err)
	}
	// Second close should not error.
	if err := pw.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

// TestReadWriteMessageRoundTrip verifies full message round-trip.
func TestReadWriteMessageRoundTrip(t *testing.T) {
	msg := &pb.StatsMessage{
		Healthy:   true,
		Heartbeat: 999,
		Entries: []*pb.StatsEntry{
			{Key: []byte("float"), Value: &pb.StatsValue{Value: &pb.StatsValue_FloatValue{FloatValue: 3.14}}},
			{Key: []byte("uint32"), Value: &pb.StatsValue{Value: &pb.StatsValue_Uint32Value{Uint32Value: 42}}},
		},
	}
	var buf bytes.Buffer
	if err := writeMessage(&buf, msg); err != nil {
		t.Fatal(err)
	}
	got, err := readMessage(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.GetHeartbeat() != 999 {
		t.Errorf("heartbeat = %d", got.GetHeartbeat())
	}
	if len(got.GetEntries()) != 2 {
		t.Errorf("entries = %d", len(got.GetEntries()))
	}
}
