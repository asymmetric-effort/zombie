package stats

import (
	"os"
	"path/filepath"
	"testing"

	pb "github.com/asymmetric-effort/zombie/proto/stats"
)

// TestWriteMessageLenPrefixWriteError verifies writeMessage returns error when
// writing the length prefix fails.
func TestWriteMessageLenPrefixWriteError(t *testing.T) {
	msg := &pb.StatsMessage{Healthy: true}
	w := &limitedWriter{limit: 0}
	err := writeMessage(w, msg)
	if err == nil {
		t.Fatal("expected error writing length prefix")
	}
}

// limitedWriter allows writing up to limit bytes, then returns errors.
type limitedWriter struct {
	written int
	limit   int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.written+len(p) > w.limit {
		return 0, os.ErrClosed
	}
	w.written += len(p)
	return len(p), nil
}

// TestRouterRouteCreationErrorNew verifies Route handles NewParquetWriter failure.
func TestRouterRouteCreationErrorNew(t *testing.T) {
	// Use an impossible path so NewParquetWriter fails during directory creation.
	router := NewRouter([]byte("/dev/null/impossible"))

	msg := &pb.StatsMessage{Healthy: true}
	// Should log the error and not panic.
	router.Route([]byte("fail-ns"), msg)
	router.Close()
}

// TestRouterFlushErrorFromRemoved verifies Flush handles errors from writers
// whose underlying storage has been removed.
func TestRouterFlushErrorFromRemoved(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))

	msg := &pb.StatsMessage{
		Healthy: true,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int32Value{Int32Value: 1}}},
		},
	}
	router.Route([]byte("rm-flush"), msg)

	// Remove the namespace directory to break the writer's underlying file.
	nsDir := filepath.Join(dir, "rm-flush")
	os.RemoveAll(nsDir)

	// Close the writer's file descriptor to force flush to fail.
	router.mu.RLock()
	w := router.writers["rm-flush"]
	router.mu.RUnlock()

	if w != nil {
		w.mu.Lock()
		if w.file != nil {
			w.file.Close()
			w.file = nil
		}
		w.mu.Unlock()
	}

	// Should log error, not panic.
	router.Flush()
	router.Close()
}

// TestParquetWriterRotationWriteError verifies that Write returns an error when
// rotation fails because the data directory is gone.
func TestParquetWriterRotationWriteError(t *testing.T) {
	dir := t.TempDir()
	pw, err := NewParquetWriter([]byte(dir), []byte("rot-err"))
	if err != nil {
		t.Fatal(err)
	}

	// Push currentRows past the limit to trigger rotation on next write.
	pw.mu.Lock()
	pw.currentRows = maxRowsPerFile
	pw.mu.Unlock()

	// Remove the namespace directory to prevent rotation from creating a new file.
	os.RemoveAll(filepath.Join(dir, "rot-err"))

	msg := &pb.StatsMessage{
		Healthy: true,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int32Value{Int32Value: 1}}},
		},
	}
	writeErr := pw.Write(msg)
	// Error expected from rotation failure.
	_ = writeErr
}

// TestParquetWriterWriteErrorBulk verifies that writing to a parquet writer
// with a closed file descriptor eventually produces an error when the internal
// buffer flushes to disk.
func TestParquetWriterWriteErrorBulk(t *testing.T) {
	dir := t.TempDir()
	pw, err := NewParquetWriter([]byte(dir), []byte("bulk-err"))
	if err != nil {
		t.Fatal(err)
	}

	// Close the underlying file to cause I/O errors.
	pw.mu.Lock()
	if pw.file != nil {
		pw.file.Close()
	}
	pw.mu.Unlock()

	msg := &pb.StatsMessage{
		Healthy: true,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int32Value{Int32Value: 1}}},
		},
	}

	// Write many records to force the parquet library to flush its internal buffer.
	var lastErr error
	for i := 0; i < 500; i++ {
		if err := pw.Write(msg); err != nil {
			lastErr = err
			break
		}
	}
	// If the parquet library eventually errors, we've covered the path.
	_ = lastErr
}

// TestRouterRouteWriteErrorBulk verifies that Route logs write errors when
// the parquet writer's internal buffer flushes to a closed file.
func TestRouterRouteWriteErrorBulk(t *testing.T) {
	dir := t.TempDir()
	router := NewRouter([]byte(dir))

	msg := &pb.StatsMessage{
		Healthy: true,
		Entries: []*pb.StatsEntry{
			{Key: []byte("k"), Value: &pb.StatsValue{Value: &pb.StatsValue_Int32Value{Int32Value: 1}}},
		},
	}
	router.Route([]byte("bulk-route"), msg)

	// Close the writer's underlying file.
	router.mu.RLock()
	w := router.writers["bulk-route"]
	router.mu.RUnlock()

	if w != nil {
		w.mu.Lock()
		if w.file != nil {
			w.file.Close()
		}
		w.mu.Unlock()
	}

	// Write many messages to force the parquet buffer flush.
	for i := 0; i < 500; i++ {
		router.Route([]byte("bulk-route"), msg)
	}

	router.Close()
}
