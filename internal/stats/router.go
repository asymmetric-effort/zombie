package stats

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	pb "github.com/asymmetric-effort/zombie/proto/stats"
)

// Router routes incoming stats messages to namespace-specific Parquet writers.
type Router struct {
	mu         sync.RWMutex
	writers    map[string]*ParquetWriter
	dataDir    []byte
	received   atomic.Int64
	dropped    atomic.Int64
	namespaces atomic.Int64
}

// NewRouter creates a Router that writes Parquet files under dataDir.
func NewRouter(dataDir []byte) *Router {
	return &Router{
		writers: make(map[string]*ParquetWriter),
		dataDir: dataDir,
	}
}

// Route sends a StatsMessage to the writer for the given namespace. If the
// namespace does not yet have a writer, one is created.
func (r *Router) Route(namespace []byte, msg *pb.StatsMessage) {
	r.received.Add(1)
	ns := string(namespace)

	r.mu.RLock()
	w, ok := r.writers[ns]
	r.mu.RUnlock()

	if !ok {
		r.mu.Lock()
		// Double-check after acquiring write lock.
		w, ok = r.writers[ns]
		if !ok {
			var err error
			w, err = NewParquetWriter(r.dataDir, namespace)
			if err != nil {
				r.mu.Unlock()
				log.Printf("stats: failed to create writer for namespace %s: %v", ns, err)
				return
			}
			r.writers[ns] = w
			r.namespaces.Add(1)
		}
		r.mu.Unlock()
	}

	if err := w.Write(msg); err != nil {
		log.Printf("stats: write error for namespace %s: %v", ns, err)
	}
}

// RecordDropped increments the dropped-message counter.
func (r *Router) RecordDropped() {
	r.dropped.Add(1)
}

// Received returns the total number of messages received.
func (r *Router) Received() int64 {
	return r.received.Load()
}

// Dropped returns the total number of messages dropped by rate limiting.
func (r *Router) Dropped() int64 {
	return r.dropped.Load()
}

// NamespaceCount returns the number of active namespaces.
func (r *Router) NamespaceCount() int64 {
	return r.namespaces.Load()
}

// ParquetFilesWritten returns the total number of Parquet files written across
// all namespaces.
func (r *Router) ParquetFilesWritten() int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var total int64
	for _, w := range r.writers {
		total += w.FilesWritten()
	}
	return total
}

// ParquetBytesWritten returns the total bytes written across all namespaces.
func (r *Router) ParquetBytesWritten() int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var total int64
	for _, w := range r.writers {
		total += w.BytesWritten()
	}
	return total
}

// Flush flushes all namespace writers to disk.
func (r *Router) Flush() {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for ns, w := range r.writers {
		if err := w.Flush(); err != nil {
			log.Printf("stats: flush error for namespace %s: %v", ns, err)
		}
	}
}

// Close closes all namespace writers.
func (r *Router) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for ns, w := range r.writers {
		if err := w.Close(); err != nil {
			log.Printf("stats: close error for namespace %s: %v", ns, err)
		}
		delete(r.writers, ns)
	}
}

// FlushPeriodically flushes writers at the given interval until the context done
// channel is closed.
func (r *Router) FlushPeriodically(done <-chan struct{}, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			r.Flush()
		}
	}
}
