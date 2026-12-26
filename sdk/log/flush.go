package log

import (
	logpb "github.com/asymmetric-effort/zombie/proto/log"
	"github.com/asymmetric-effort/zombie/sdk/internal"
	"google.golang.org/protobuf/proto"
)

const (
	// flushChannelSize is the capacity of the flush channel.
	// If the channel is full, records are dropped.
	flushChannelSize = 1024
)

var (
	// flushCh is the channel that carries batches of records to the writer goroutine.
	// A goroutine at the other end writes them to zombied.
	// If the channel is full, records are dropped.
	flushCh = make(chan []*logpb.LogRecord, flushChannelSize)
)

// Flush copies the buffered records to the flush channel under the mutex.
// A goroutine at the other end writes them to zombied. If the channel is
// full, records are dropped and Flush does not block.
func Flush() {
	mu.Lock()
	if len(records) == 0 {
		mu.Unlock()
		return
	}
	batch := records
	records = nil
	mu.Unlock()

	// Try to write directly to the logs socket if available.
	if writeToLogsSocket(batch) {
		return
	}

	// Non-blocking send: drop if the channel is full.
	select {
	case flushCh <- batch:
	default:
		// Channel full -- records are dropped.
	}
}

// FlushAndWait copies the buffered records to the flush channel and blocks
// until they are consumed. This ensures zombied has the data before returning.
func FlushAndWait() {
	mu.Lock()
	if len(records) == 0 {
		mu.Unlock()
		return
	}
	batch := records
	records = nil
	mu.Unlock()

	// Try to write directly to the logs socket if available.
	if writeToLogsSocket(batch) {
		return
	}

	// Blocking send: wait until the consumer reads the batch.
	flushCh <- batch
}

// writeToLogsSocket serialises a batch of log records as a LogWrapper protobuf
// and writes it to the logs socket with length-prefixed framing.
// Returns true if the socket was available and the write succeeded.
func writeToLogsSocket(batch []*logpb.LogRecord) bool {
	conn := internal.ActiveConn
	if conn == nil || conn.LogsConn == nil {
		return false
	}

	wrapper := &logpb.LogWrapper{
		Records: batch,
	}
	data, err := proto.Marshal(wrapper)
	if err != nil {
		return false
	}
	if err := internal.WriteFrame(conn.LogsConn, data); err != nil {
		return false
	}
	return true
}

// DrainFlushChannel reads all pending batches from the flush channel.
// Used for testing to verify flushed records.
func DrainFlushChannel() [][]*logpb.LogRecord {
	var batches [][]*logpb.LogRecord
	for {
		select {
		case batch := <-flushCh:
			batches = append(batches, batch)
		default:
			return batches
		}
	}
}
